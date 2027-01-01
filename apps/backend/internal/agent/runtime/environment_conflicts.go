package runtime

import "github.com/kandev/kandev/internal/agent/runtime/lifecycle"

// RepositoryBindingDraft is an unsaved repository binding set checked for
// launch conflicts before it is written.
type RepositoryBindingDraft = lifecycle.RepositoryBindingDraft

// TaskEnvironmentConflictRequest names the launch inputs a conflict check
// evaluates.
type TaskEnvironmentConflictRequest = lifecycle.TaskEnvironmentConflictRequest

// TaskEnvironmentPendingResult is the outcome of a pending check.
type TaskEnvironmentPendingResult = lifecycle.TaskEnvironmentPendingResult

// ReloadsEnvironmentOnRestart reports whether restarting the agent delivers and
// records current environment values without replacing the task environment.
func ReloadsEnvironmentOnRestart(executorType string) bool {
	return lifecycle.ReloadsEnvironmentOnRestart(executorType)
}

// TaskEnvironmentConflictResult contains redacted conflict keys and source
// disposition rows for a task environment preview.
type TaskEnvironmentConflictResult = lifecycle.TaskEnvironmentConflictResult
