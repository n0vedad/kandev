package service

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/kandev/kandev/internal/common/logger"
	taskmodels "github.com/kandev/kandev/internal/task/models"
	"go.uber.org/zap"
)

const (
	// agentStoppedSettleDelay covers the gap between the end of a turn or a
	// background job and the turn that continues the work.
	agentStoppedSettleDelay  = 30 * time.Second
	agentStoppedCheckTimeout = 10 * time.Second

	payloadBackgroundWork        = "background_work"
	payloadBackgroundWorkRunning = "running"
)

// AgentActivityReader reports whether a session still has work in progress.
type AgentActivityReader interface {
	GetTaskSession(ctx context.Context, id string) (*taskmodels.TaskSession, error)
	ListSessionIDsWithOpenBackgroundWork(ctx context.Context) ([]string, error)
}

// AgentStoppedHandler receives one call for each time an agent stops.
// backgroundWorkOpen is true when the wait ended while a job was still open.
type AgentStoppedHandler func(ctx context.Context, taskID, sessionID, turnID string, backgroundWorkOpen bool)

// AgentStoppedWatcher detects that an agent stopped working: its turn ended, no
// new turn started, and either no background job is open or the wait for the
// open jobs exceeded its limit. Pending waits are in memory only.
type AgentStoppedWatcher struct {
	activity AgentActivityReader
	onStop   AgentStoppedHandler
	maxWait  time.Duration
	logger   *logger.Logger

	mu      sync.Mutex
	pending map[string]*agentStop
	closed  bool
}

type agentStop struct {
	taskID    string
	sessionID string
	turnID    string
	deadline  time.Time
	timer     *time.Timer
	// revision changes when background work changes, so a check that began
	// before the change cannot replace the newer schedule.
	revision uint64
}

func NewAgentStoppedWatcher(
	activity AgentActivityReader,
	onStop AgentStoppedHandler,
	maxWait time.Duration,
	log *logger.Logger,
) *AgentStoppedWatcher {
	return &AgentStoppedWatcher{
		activity: activity,
		onStop:   onStop,
		maxWait:  maxWait,
		logger:   log,
		pending:  make(map[string]*agentStop),
	}
}

// TurnStarted cancels the wait of the session. A late start event of the turn
// that already ended is ignored.
func (w *AgentStoppedWatcher) TurnStarted(sessionID, turnID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if stop := w.pending[sessionID]; stop != nil && stop.turnID != turnID {
		w.dropLocked(stop)
	}
}

// TurnCompleted starts the wait for the session.
func (w *AgentStoppedWatcher) TurnCompleted(taskID, sessionID, turnID string) {
	if taskID == "" || sessionID == "" || turnID == "" {
		return
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return
	}
	if previous := w.pending[sessionID]; previous != nil {
		w.dropLocked(previous)
	}
	stop := &agentStop{
		taskID:    taskID,
		sessionID: sessionID,
		turnID:    turnID,
		deadline:  time.Now().Add(w.maxWait),
	}
	stop.timer = time.AfterFunc(agentStoppedSettleDelay, func() { w.check(stop) })
	w.pending[sessionID] = stop
}

// BackgroundWorkChanged checks a waiting session again. It never moves the
// check past the deadline.
func (w *AgentStoppedWatcher) BackgroundWorkChanged(sessionID string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	stop := w.pending[sessionID]
	if stop == nil {
		return
	}
	stop.revision++
	stop.timer.Reset(min(agentStoppedSettleDelay, max(0, time.Until(stop.deadline))))
}

// Close cancels all waits.
func (w *AgentStoppedWatcher) Close() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	for _, stop := range w.pending {
		w.dropLocked(stop)
	}
}

func (w *AgentStoppedWatcher) dropLocked(stop *agentStop) {
	stop.timer.Stop()
	delete(w.pending, stop.sessionID)
}

func (w *AgentStoppedWatcher) check(stop *agentStop) {
	w.mu.Lock()
	if w.pending[stop.sessionID] != stop {
		w.mu.Unlock()
		return
	}
	revision := stop.revision
	w.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), agentStoppedCheckTimeout)
	waiting := w.waitsForInput(ctx, stop.sessionID)
	open := waiting && w.hasOpenBackgroundWork(ctx, stop.sessionID)
	cancel()

	if w.settle(stop, revision, waiting, open) {
		w.onStop(context.Background(), stop.taskID, stop.sessionID, stop.turnID, open)
	}
}

// settle applies the result of a check and reports whether the agent stopped.
func (w *AgentStoppedWatcher) settle(stop *agentStop, revision uint64, waiting, open bool) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.pending[stop.sessionID] != stop {
		return false
	}
	if remaining := time.Until(stop.deadline); waiting && open && remaining > 0 {
		if stop.revision == revision {
			stop.timer.Reset(remaining)
		}
		return false
	}
	w.dropLocked(stop)
	return waiting
}

func (w *AgentStoppedWatcher) waitsForInput(ctx context.Context, sessionID string) bool {
	session, err := w.activity.GetTaskSession(ctx, sessionID)
	if err != nil {
		w.logger.Warn("failed to read session for agent stopped notification",
			zap.String("session_id", sessionID), zap.Error(err))
		return false
	}
	return session != nil && session.State == taskmodels.TaskSessionStateWaitingForInput
}

// hasOpenBackgroundWork treats a failed read as open work, so the notification
// waits for the deadline instead of reporting a stop that is not confirmed.
func (w *AgentStoppedWatcher) hasOpenBackgroundWork(ctx context.Context, sessionID string) bool {
	sessionIDs, err := w.activity.ListSessionIDsWithOpenBackgroundWork(ctx)
	if err != nil {
		w.logger.Warn("failed to read background work for agent stopped notification",
			zap.String("session_id", sessionID), zap.Error(err))
		return true
	}
	return slices.Contains(sessionIDs, sessionID)
}

// HandleAgentStopped notifies that an agent stopped working on a task.
func (s *Service) HandleAgentStopped(ctx context.Context, taskID, sessionID, turnID string, backgroundWorkOpen bool) {
	var payload map[string]string
	if backgroundWorkOpen {
		payload = map[string]string{payloadBackgroundWork: payloadBackgroundWorkRunning}
	}
	s.handleSemanticOccurrence(ctx, taskID, sessionID, turnID, EventTaskSessionAgentStopped, payload)
}

func agentStoppedMessage(taskTitle string, backgroundWorkOpen bool) (string, string) {
	body := "The agent stopped working."
	if taskTitle != "" {
		body = fmt.Sprintf("The agent stopped working on %q.", taskTitle)
	}
	if backgroundWorkOpen {
		body += " A background job is still running."
	}
	return "Agent stopped working", body
}
