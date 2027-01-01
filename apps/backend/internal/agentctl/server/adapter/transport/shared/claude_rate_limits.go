package shared

import (
	"time"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

const claudeRateLimitMetaKey = "_claude/rateLimit"

// ClaudeAccountLimits returns the account limits that claude-agent-acp attaches
// to usage updates, or nil. Reports without window utilization are ignored, so
// they never replace a complete one.
func ClaudeAccountLimits(meta map[string]any, now time.Time) *streams.AccountLimits {
	rateLimit, _ := meta[claudeRateLimitMetaKey].(map[string]any)
	windows, _ := rateLimit["unifiedWindows"].(map[string]any)
	if len(windows) == 0 {
		return nil
	}
	return &streams.AccountLimits{ObservedAt: now.UTC(), RateLimit: rateLimit}
}
