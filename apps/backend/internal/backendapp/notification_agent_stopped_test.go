package backendapp

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	"github.com/kandev/kandev/internal/notifications/models"
	notificationservice "github.com/kandev/kandev/internal/notifications/service"
	notificationstore "github.com/kandev/kandev/internal/notifications/store"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	userstore "github.com/kandev/kandev/internal/user/store"
)

type agentActivityStub struct{ open []string }

func (*agentActivityStub) GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error) {
	return &taskmodels.TaskSession{State: taskmodels.TaskSessionStateWaitingForInput}, nil
}

func (a *agentActivityStub) ListSessionIDsWithOpenBackgroundWork(context.Context) ([]string, error) {
	return a.open, nil
}

func TestAgentStoppedNotificationFollowsBusEvents(t *testing.T) {
	ctx := context.Background()
	db, err := sqlx.Open("sqlite3", ":memory:")
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1)
	repo, cleanup, err := notificationstore.Provide(ctx, db, db)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cleanup() })
	log, err := logger.NewFromZap(zap.NewNop())
	require.NoError(t, err)
	capture := &turnFailureCapture{}
	svc := notificationservice.NewService(repo, nil, nil, log, nil, false)
	svc.RegisterProvider(models.ProviderTypeApprise, capture)
	for name, event := range map[string]string{"stopped": "session.agent_stopped", "turns": "session.turn_finished"} {
		_, err = svc.CreateProvider(ctx, userstore.DefaultUserID, name, models.ProviderTypeApprise, map[string]interface{}{}, true, []string{event})
		require.NoError(t, err)
	}

	synctest.Test(t, func(t *testing.T) {
		activity := &agentActivityStub{open: []string{"s"}}
		b := bus.NewMemoryEventBus(log)
		watcher := subscribeAgentStoppedNotifications(b, svc, activity, time.Hour, log)
		defer watcher.Close()
		publishTurn := func(subject, turnID string, metadata map[string]interface{}) {
			data := map[string]interface{}{"task_id": "t", "session_id": "s", "id": turnID, "metadata": metadata}
			require.NoError(t, b.Publish(ctx, subject, bus.NewEvent(subject, "test", data)))
		}
		endJob := func() {
			activity.open = nil
			require.NoError(t, b.Publish(ctx, events.BuildBackgroundWorkUpdatedSubject("s"),
				bus.NewEvent(events.BackgroundWorkUpdated, "test", &streams.WorkloadRunObservation{SessionID: "s"})))
		}
		wait := func(d time.Duration) { time.Sleep(d); synctest.Wait() }

		publishTurn(events.TurnStarted, "a", nil)
		publishTurn(events.TurnCompleted, "a", nil)
		wait(10 * time.Minute)
		endJob()
		wait(2 * time.Second)
		publishTurn(events.TurnStarted, "b", nil)
		wait(10 * time.Minute)
		require.Empty(t, capture.messages)

		publishTurn(events.TurnCompleted, "b", nil)
		wait(time.Minute)
		require.Len(t, capture.messages, 1)
		require.Equal(t, "session.agent_stopped", capture.messages[0].EventType)
		require.Equal(t, "b", capture.messages[0].OccurrenceID)

		publishTurn(events.TurnStarted, "c", nil)
		publishTurn(events.TurnCompleted, "c", map[string]interface{}{taskmodels.TurnMetaKeyErrorTerminated: true})
		wait(2 * time.Hour)
		require.Len(t, capture.messages, 1)
	})
}
