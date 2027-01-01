package lifecycle

import (
	"testing"

	"github.com/stretchr/testify/require"

	runtimeenv "github.com/kandev/kandev/internal/agent/runtime/environment"
	"github.com/kandev/kandev/internal/task/models"
)

// restartInContainer runs the launch-record step of a resume that keeps the
// task container.
func (f *slotTestFixture) restartInContainer(executorType models.ExecutorType, previousID, executionID string, reattached bool) {
	f.t.Helper()
	f.setCurrentExecution(executionID)
	ctx := f.contextFor("launcher")
	req := &LaunchRequest{
		TaskID: "task-1", SessionID: "session-1", TaskEnvironmentID: "environment-1",
		WorkspaceID: f.task.WorkspaceID, PreviousExecutionID: previousID, ExecutorType: string(executorType),
		EnvironmentDefinitions: executorProfileEnvironmentDefinitionsFromProfile(f.profile),
	}
	_, err := f.manager.resolveStrictEnvironment(ctx, executionID, req, &testAgent{id: "test-agent", enabled: true}, f.agent)
	require.NoError(f.t, err)
	f.manager.recordLaunchEnvironment(ctx, f.resumedExecution(executionID, reattached), req)
}

func TestContainerAgentRestartRecordsDeliveredValues(t *testing.T) {
	for _, executorType := range []models.ExecutorType{models.ExecutorTypeLocalDocker, models.ExecutorTypeRemoteDocker} {
		t.Run(string(executorType), func(t *testing.T) {
			f := newSlotTestFixture(t)
			secret := f.createShared("token", "synthetic-one")
			f.bindSlot(f.profile, "REVIEW_KEY", "review", "ws-1", secret)
			f.launch("execution-1")
			viewer := f.contextFor("viewer")

			f.rotateShared(secret, "synthetic-two")
			changes, recorded, err := f.pending(viewer)
			require.NoError(t, err)
			require.True(t, recorded)
			require.Len(t, changes, 1)

			f.restartInContainer(executorType, "execution-1", "execution-2", true)
			changes, _, err = f.pending(viewer)
			require.NoError(t, err)
			require.Len(t, changes, 1, "a reattached agent keeps its old values")

			f.restartInContainer(executorType, "execution-2", "execution-3", false)
			changes, recorded, err = f.pending(viewer)
			require.NoError(t, err)
			require.True(t, recorded, "a new agent process received the current values")
			require.Empty(t, changes)

			f.rotateShared(secret, "synthetic-three")
			changes, recorded, err = f.pending(viewer)
			require.NoError(t, err)
			require.True(t, recorded)
			require.Len(t, changes, 1, "a later change is noticed again")
		})
	}
}

func TestContainerAgentRestartKeepsWarningAboutRemovedKeys(t *testing.T) {
	f := newSlotTestFixture(t)
	secret := f.createShared("token", "synthetic-one")
	f.bindSlot(f.profile, "REVIEW_KEY", "review", "ws-1", secret)
	f.profile.EnvVars = append(f.profile.EnvVars, models.ProfileEnvVar{Key: "OLD_KEY", Value: "synthetic-old"})
	f.launch("execution-1")
	viewer := f.contextFor("viewer")
	entries := f.profile.EnvVars

	f.rotateShared(secret, "synthetic-two")
	f.profile.EnvVars = entries[:1]
	f.restartInContainer(models.ExecutorTypeRemoteDocker, "execution-1", "execution-2", false)
	changes, recorded, err := f.pending(viewer)
	require.NoError(t, err)
	require.True(t, recorded)
	require.Equal(t, []runtimeenv.KeyChange{{Key: "OLD_KEY", Change: runtimeenv.KeyRemoved}}, changes,
		"the container can still hold a removed key")

	f.profile.EnvVars = entries
	status, err := f.manager.TaskEnvironmentPendingStatus(viewer, "session-1", f.pendingRequest())
	require.NoError(t, err)
	require.True(t, status.Untracked, "a restored key is not verified as delivered")
}
