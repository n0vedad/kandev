package acpv2

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

func TestClaudeAccountLimitsTravelWithTheContextWindow(t *testing.T) {
	f := newWireFixture(t)
	f.initialize()
	f.newSession(fixtureSession)

	usage := func(meta map[string]any) *streams.AccountLimits {
		f.update(fixtureSession, map[string]any{"sessionUpdate": "usage_update", "used": 10, "size": 100, "_meta": meta})
		return f.event(streams.EventTypeContextWindow).AccountLimits
	}
	limits := usage(map[string]any{"_claude/rateLimit": map[string]any{
		"status": "allowed",
		"unifiedWindows": map[string]any{
			"five_hour": map[string]any{"utilization": 0.6, "resetsAt": 1797886800},
		},
	}})
	require.NotNil(t, limits)
	require.False(t, limits.ObservedAt.IsZero())
	require.Contains(t, limits.RateLimit["unifiedWindows"], "five_hour")

	require.Nil(t, usage(map[string]any{"_claude/model": "m"}))
	require.Nil(t, usage(map[string]any{"_claude/rateLimit": map[string]any{"status": "allowed"}}))

	// An update without counts repeats the known window with the new limits.
	f.update(fixtureSession, map[string]any{"sessionUpdate": "usage_update", "_meta": map[string]any{
		"_claude/rateLimit": map[string]any{"unifiedWindows": map[string]any{"seven_day": map[string]any{"utilization": 0.2}}},
	}})
	event := f.event(streams.EventTypeContextWindow)
	require.NotNil(t, event.AccountLimits)
	require.Equal(t, int64(10), event.ContextWindowUsed)
}
