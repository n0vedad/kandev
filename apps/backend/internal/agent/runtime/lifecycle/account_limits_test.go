package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestAccountLimitsAreSavedPerProfileAndSession(t *testing.T) {
	m := newTestManager(t)
	m.dataDir = t.TempDir()
	dir := filepath.Join(m.dataDir, "claude-rate-limits")
	start := time.Date(2026, 12, 25, 20, 0, 0, 0, time.UTC)

	// Through JSON, as events arrive from agentctl.
	send := func(execution *AgentExecution, at time.Time, used float64) {
		t.Helper()
		body, err := json.Marshal(streams.AgentEvent{
			Type: streams.EventTypeContextWindow, SessionID: "acp-1", ContextWindowSize: 100, ContextWindowUsed: 10,
			AccountLimits: &streams.AccountLimits{ObservedAt: at, RateLimit: map[string]any{
				"unifiedWindows": map[string]any{"five_hour": map[string]any{"utilization": used}},
			}},
		})
		require.NoError(t, err)
		var event streams.AgentEvent
		require.NoError(t, json.Unmarshal(body, &event))
		m.handleAgentEvent(execution, event)
	}
	check := func(file, profile string, used float64) {
		t.Helper()
		body, err := os.ReadFile(filepath.Join(dir, file))
		require.NoError(t, err)
		var got struct {
			ProfileID string    `json:"profile_id"`
			UpdatedAt time.Time `json:"updated_at"`
			RateLimit struct {
				UnifiedWindows map[string]struct {
					Utilization float64 `json:"utilization"`
				} `json:"unifiedWindows"`
			} `json:"rate_limit"`
		}
		require.NoError(t, json.Unmarshal(body, &got))
		require.Equal(t, profile, got.ProfileID)
		require.False(t, got.UpdatedAt.IsZero())
		require.InDelta(t, used, got.RateLimit.UnifiedWindows["five_hour"].Utilization, 1e-9)
	}

	// A dynamic profile runs with one of its candidates.
	first := &AgentExecution{ID: "e1", SessionID: "s1", AgentProfileID: "dynamic", ExecutionProfileID: "p1"}
	send(first, start.Add(time.Minute), 0.6)
	check("p1.json", "p1", 0.6)
	check("session-s1.json", "p1", 0.6)

	// A replayed older observation must not win.
	send(first, start, 0.1)
	check("p1.json", "p1", 0.6)

	// After a switch the session names the other account.
	send(&AgentExecution{ID: "e2", SessionID: "s1", AgentProfileID: "p2"}, start.Add(2*time.Minute), 0.2)
	check("p1.json", "p1", 0.6)
	check("p2.json", "p2", 0.2)
	check("session-s1.json", "p2", 0.2)

	send(&AgentExecution{ID: "e3", SessionID: "../x", AgentProfileID: "p3"}, start.Add(3*time.Minute), 0.3)
	m.handleAgentEvent(first, streams.AgentEvent{Type: streams.EventTypeContextWindow, ContextWindowSize: 100})
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, entries, 3)
}
