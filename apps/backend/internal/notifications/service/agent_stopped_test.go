package service

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/common/logger"
	taskmodels "github.com/kandev/kandev/internal/task/models"
)

type fakeAgentActivity struct {
	state   taskmodels.TaskSessionState
	open    []string
	openErr error
}

func (f *fakeAgentActivity) GetTaskSession(context.Context, string) (*taskmodels.TaskSession, error) {
	return &taskmodels.TaskSession{State: f.state}, nil
}

func (f *fakeAgentActivity) ListSessionIDsWithOpenBackgroundWork(context.Context) ([]string, error) {
	return f.open, f.openErr
}

type agentStopCall struct {
	turnID string
	open   bool
	after  time.Duration
}

// Each step runs at a point in time after the turn "t1" of session "s" ended.
func TestAgentStoppedWatcher(t *testing.T) {
	const maxWait = 3 * time.Hour
	type step struct {
		at time.Duration
		do func(*AgentStoppedWatcher, *fakeAgentActivity)
	}
	endJob := func(w *AgentStoppedWatcher, a *fakeAgentActivity) {
		a.open = nil
		w.BackgroundWorkChanged("s")
	}
	startTurn := func(w *AgentStoppedWatcher, _ *fakeAgentActivity) { w.TurnStarted("s", "t2") }
	for name, tc := range map[string]struct {
		activity fakeAgentActivity
		steps    []step
		want     []agentStopCall
	}{
		"no background job": {
			activity: fakeAgentActivity{open: []string{"other"}},
			want:     []agentStopCall{{"t1", false, agentStoppedSettleDelay}},
		},
		"job ends without a new turn": {
			activity: fakeAgentActivity{open: []string{"s"}},
			steps:    []step{{time.Hour, endJob}},
			want:     []agentStopCall{{"t1", false, time.Hour + agentStoppedSettleDelay}},
		},
		"job end starts a new turn": {
			activity: fakeAgentActivity{open: []string{"s"}},
			steps:    []step{{time.Hour, endJob}, {time.Hour + 3*time.Second, startTurn}},
		},
		"job outlives the wait and ends later": {
			activity: fakeAgentActivity{open: []string{"s"}},
			steps:    []step{{maxWait + time.Hour, endJob}},
			want:     []agentStopCall{{"t1", true, maxWait}},
		},
		"job updates do not move the deadline": {
			activity: fakeAgentActivity{open: []string{"s"}},
			steps: []step{{maxWait - time.Second, func(w *AgentStoppedWatcher, _ *fakeAgentActivity) {
				w.BackgroundWorkChanged("s")
			}}},
			want: []agentStopCall{{"t1", true, maxWait}},
		},
		"unreadable background work waits for the deadline": {
			activity: fakeAgentActivity{openErr: errors.New("busy")},
			want:     []agentStopCall{{"t1", true, maxWait}},
		},
		"next turn starts at once": {
			steps: []step{{time.Second, startTurn}},
		},
		"late start event of the ended turn": {
			steps: []step{{time.Second, func(w *AgentStoppedWatcher, _ *fakeAgentActivity) { w.TurnStarted("s", "t1") }}},
			want:  []agentStopCall{{"t1", false, agentStoppedSettleDelay}},
		},
		"second turn replaces the first": {
			steps: []step{{10 * time.Second, func(w *AgentStoppedWatcher, _ *fakeAgentActivity) {
				w.TurnStarted("s", "t2")
				w.TurnCompleted("task", "s", "t2")
			}}},
			want: []agentStopCall{{"t2", false, 10*time.Second + agentStoppedSettleDelay}},
		},
		"session does not wait for input": {
			activity: fakeAgentActivity{state: taskmodels.TaskSessionStateFailed},
		},
		"closed": {
			steps: []step{{time.Second, func(w *AgentStoppedWatcher, _ *fakeAgentActivity) {
				w.Close()
				w.TurnCompleted("task", "s", "t2")
			}}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				log, err := logger.NewFromZap(zap.NewNop())
				require.NoError(t, err)
				activity := tc.activity
				if activity.state == "" {
					activity.state = taskmodels.TaskSessionStateWaitingForInput
				}
				var got []agentStopCall
				begin := time.Now()
				w := NewAgentStoppedWatcher(&activity, func(_ context.Context, _, _, turnID string, open bool) {
					got = append(got, agentStopCall{turnID, open, time.Since(begin)})
				}, maxWait, log)
				w.TurnCompleted("task", "s", "t1")
				for _, s := range tc.steps {
					time.Sleep(time.Until(begin.Add(s.at)))
					synctest.Wait()
					s.do(w, &activity)
				}
				time.Sleep(2 * maxWait)
				synctest.Wait()
				require.Equal(t, tc.want, got)
				require.Empty(t, w.pending)
			})
		})
	}
}

func TestAgentStoppedMessage(t *testing.T) {
	title, body := agentStoppedMessage("Fix login", true)
	require.Equal(t, "Agent stopped working", title)
	require.Equal(t, `The agent stopped working on "Fix login". A background job is still running.`, body)
	_, body = agentStoppedMessage("", false)
	require.Equal(t, "The agent stopped working.", body)
}
