package backendapp

import (
	"context"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	"github.com/kandev/kandev/internal/events"
	"github.com/kandev/kandev/internal/events/bus"
	notificationservice "github.com/kandev/kandev/internal/notifications/service"
)

// subscribeAgentStoppedNotifications feeds turn and background-work events to
// the watcher that decides when an agent stopped working.
func subscribeAgentStoppedNotifications(
	eventBus bus.EventBus,
	svc *notificationservice.Service,
	activity notificationservice.AgentActivityReader,
	maxWait time.Duration,
	log *logger.Logger,
) *notificationservice.AgentStoppedWatcher {
	watcher := notificationservice.NewAgentStoppedWatcher(activity, svc.HandleAgentStopped, maxWait, log)
	subscribe := func(subject string, handler bus.EventHandler) {
		if _, err := eventBus.Subscribe(subject, handler); err != nil {
			log.Error("Failed to subscribe to agent stopped notifications",
				zap.String("subject", subject), zap.Error(err))
		}
	}
	subscribe(events.TurnStarted, func(_ context.Context, event *bus.Event) error {
		if data, ok := event.Data.(map[string]interface{}); ok {
			sessionID, _ := data["session_id"].(string)
			turnID, _ := data["id"].(string)
			watcher.TurnStarted(sessionID, turnID)
		}
		return nil
	})
	subscribe(events.TurnCompleted, func(_ context.Context, event *bus.Event) error {
		data, ok := event.Data.(map[string]interface{})
		if !ok || !shouldNotifyTurnCompleted(data) {
			return nil
		}
		taskID, _ := data["task_id"].(string)
		sessionID, _ := data["session_id"].(string)
		turnID, _ := data["id"].(string)
		watcher.TurnCompleted(taskID, sessionID, turnID)
		return nil
	})
	subscribe(events.BuildBackgroundWorkUpdatedWildcardSubject(), func(_ context.Context, event *bus.Event) error {
		var payload struct {
			SessionID string `json:"session_id"`
		}
		if decodeEventData(event.Data, &payload) {
			watcher.BackgroundWorkChanged(payload.SessionID)
		}
		return nil
	})
	return watcher
}
