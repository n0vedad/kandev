import { expect, test } from "../../fixtures/docker-test-base";
import { dockerExec, dockerFindContainerByTaskID } from "../../helpers/docker";
import { waitForLatestSessionDone } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const KEY = "E2E_RELOAD_SECRET";

/** Values of KEY in the environments of the container's processes, without those of docker exec. */
function processValues(containerID: string): string[] {
  const script = [
    "for p in /proc/[0-9]*",
    "do",
    `[ "$p" = "/proc/$$" ] || tr '\\0' '\\n' < $p/environ`,
    "done 2>/dev/null | sed -n 's/^" + KEY + "=//p' | sort -u",
  ].join("\n");
  return dockerExec(containerID, "sh", "-c", script).stdout.split("\n").filter(Boolean);
}

test.describe("Docker environment reload", () => {
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.1
  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.2
  test("delivers a rotated secret and keeps the container, its files and the conversation", async ({
    apiClient,
    seedData,
    testPage,
  }) => {
    test.setTimeout(180_000);
    const secret = await apiClient.createSecret("E2E Reload Secret", "value-one");
    await apiClient.updateRepository(seedData.repositoryId, {
      secret_bindings: [{ key: KEY, secret_id: secret.id }],
    });

    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Docker environment reload",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
          executor_profile_id: seedData.dockerExecutorProfileId,
        },
      );
      await waitForLatestSessionDone(apiClient, task.id, 1, "Waiting for the first Docker turn");
      const containerID = dockerFindContainerByTaskID(task.id);
      if (!containerID) throw new Error("the task container was not found");
      expect(processValues(containerID)).toContain("value-one");
      expect(dockerExec(containerID, "touch", "/workspace/uncommitted.txt").status).toBe(0);

      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const warning = testPage.getByTestId("env-chat-warning");
      await expect(warning).toHaveCount(0);

      await apiClient.updateSecretValue(secret.id, "value-two");
      await expect(warning).toHaveAttribute("data-state", "pending", { timeout: 30_000 });
      await testPage.getByTestId("env-chat-warning-reload").click();

      await expect
        .poll(() => processValues(containerID), { timeout: 60_000 })
        .toContain("value-two");
      await expect(warning).toHaveCount(0, { timeout: 30_000 });
      expect(dockerFindContainerByTaskID(task.id)).toBe(containerID);
      expect(dockerExec(containerID, "test", "-f", "/workspace/uncommitted.txt").status).toBe(0);
      const { sessions } = await apiClient.listTaskSessions(task.id);
      expect(sessions).toHaveLength(1);

      await apiClient.updateSecretValue(secret.id, "value-three");
      await expect(warning).toHaveAttribute("data-state", "pending", { timeout: 30_000 });
    } finally {
      await apiClient.updateRepository(seedData.repositoryId, { secret_bindings: [] });
      await apiClient.deleteSecret(secret.id);
    }
  });
});
