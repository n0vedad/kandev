package streams

import "time"

// AccountLimits are usage limits a provider reported for the account of a
// running agent. They hold no credential and do not name the account.
type AccountLimits struct {
	// ObservedAt is when agentctl received them. Delivery may replay events, so
	// consumers keep the newest observation, not the last one delivered.
	ObservedAt time.Time `json:"observed_at"`

	// RateLimit is the provider's report as received.
	RateLimit map[string]any `json:"rate_limit"`
}
