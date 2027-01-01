package lifecycle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"go.uber.org/zap"

	"github.com/kandev/kandev/internal/agentctl/types/streams"
)

// accountLimitSnapshot is the file a usage display reads.
type accountLimitSnapshot struct {
	ProfileID string         `json:"profile_id"`
	UpdatedAt time.Time      `json:"updated_at"`
	RateLimit map[string]any `json:"rate_limit"`
}

// saveAccountLimits keeps the limits an agent reported, in
// <Kandev home>/claude-rate-limits: <profile>.json for the account and
// session-<session>.json for the session. The profile is the concrete one, so a
// session of a dynamic profile shows the account it currently runs with. The
// backend writes them because the agent may run on another machine.
func (m *Manager) saveAccountLimits(execution *AgentExecution, limits *streams.AccountLimits) {
	if limits == nil || m.dataDir == "" {
		return
	}
	profile, session := execution.ExecutionProfileID, execution.SessionID
	if profile == "" {
		profile = execution.AgentProfileID
	}
	if !plainFileName(profile) || !plainFileName(session) {
		return
	}
	snapshot := accountLimitSnapshot{ProfileID: profile, UpdatedAt: limits.ObservedAt, RateLimit: limits.RateLimit}
	m.accountLimitsMu.Lock()
	defer m.accountLimitsMu.Unlock()
	for _, name := range []string{profile + ".json", "session-" + session + ".json"} {
		err := writeAccountLimits(filepath.Join(m.dataDir, "claude-rate-limits", name), snapshot)
		if err != nil {
			m.logger.Warn("could not save the account limits", zap.Error(err))
		}
	}
}

func plainFileName(name string) bool {
	return name != "" && name != "." && name != ".." && name == filepath.Base(name)
}

// writeAccountLimits replaces the file in one step, because a display may read
// it meanwhile, and only with a newer observation: delivery may replay events.
func writeAccountLimits(file string, snapshot accountLimitSnapshot) error {
	var saved accountLimitSnapshot
	existing, err := os.ReadFile(file)
	if err == nil && json.Unmarshal(existing, &saved) == nil && !snapshot.UpdatedAt.After(saved.UpdatedAt) {
		return nil
	}
	body, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	dir := filepath.Dir(file)
	err = os.MkdirAll(dir, 0o700)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(body)
	closeErr := tmp.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}
