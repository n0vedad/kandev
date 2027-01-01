package acp

import (
	"encoding/json"
	"testing"

	acp "github.com/coder/acp-go-sdk"
	"github.com/stretchr/testify/require"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// The first frame is one claude-agent-acp 0.118.1 sent.
func TestClaudeAccountLimitsTravelWithTheContextWindow(t *testing.T) {
	for name, tt := range map[string]struct {
		meta string
		want bool
	}{
		"limits": {`"_claude/rateLimit":{"status":"allowed","resetsAt":1797886800,"rateLimitType":"five_hour",` +
			`"unifiedWindows":{"five_hour":{"utilization":0.6,"resetsAt":1797886800,"status":"allowed"},` +
			`"seven_day":{"utilization":0.32,"resetsAt":1798383600,"status":"allowed"}}}`, true},
		"no limits":              {`"_claude/model":"m"`, false},
		"limits without windows": {`"_claude/rateLimit":{"status":"allowed"}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			var n acp.SessionNotification
			require.NoError(t, json.Unmarshal([]byte(`{"sessionId":"s1","update":{"sessionUpdate":"usage_update",`+
				`"used":10,"size":100,"_meta":{`+tt.meta+`}}}`), &n))
			a := newTestAdapter()
			a.handleACPUpdate(n, 0)

			var got *streams.AgentEvent
			for _, event := range drainEvents(a) {
				if event.Type == streams.EventTypeContextWindow {
					got = &event
				}
			}
			require.NotNil(t, got)
			if !tt.want {
				require.Nil(t, got.AccountLimits)
				return
			}
			require.NotNil(t, got.AccountLimits)
			require.False(t, got.AccountLimits.ObservedAt.IsZero())
			require.Len(t, got.AccountLimits.RateLimit["unifiedWindows"], 2)
		})
	}
}
