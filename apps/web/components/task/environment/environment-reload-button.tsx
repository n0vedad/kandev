"use client";

import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { isSessionStoppable, isSessionWorking } from "@/hooks/domains/session/session-action-state";
import { useSessionRestart } from "@/hooks/domains/session/use-session-restart";
import { isSessionSubmissionBlocked } from "@/lib/session-recovery-flow";
import type { TaskSession } from "@/lib/types/http";

/** A reload ends the agent process, so nothing may still depend on it. */
function isIdle(session: TaskSession): boolean {
  return !(
    isSessionWorking(session.state) ||
    session.pending_action ||
    session.foreground_activity ||
    session.parked_on_background_work
  );
}

/** Restarts an idle agent in its container so that it receives current values. */
export function EnvironmentReloadButton({
  session,
  className,
}: {
  session: TaskSession;
  className?: string;
}) {
  const { t } = useTranslation();
  const { restart, isRestarting } = useSessionRestart(session.id, session.task_id);
  const clearEnvironmentApplyPending = useAppStore((state) => state.clearEnvironmentApplyPending);
  // Without a verified connection the agent cannot be stopped, so a restart fails.
  if (!isSessionStoppable(session.state) || isSessionSubmissionBlocked(session)) return null;
  const idle = isIdle(session);
  return (
    <Button
      type="button"
      variant="link"
      size="sm"
      className={className}
      data-testid="env-chat-warning-reload"
      disabled={!idle || isRestarting}
      title={idle ? undefined : t("task:envPanelReloadBusy")}
      onClick={async () => {
        if (await restart()) clearEnvironmentApplyPending(session.id);
      }}
    >
      {t("task:envPanelReloadEnvironment")}
    </Button>
  );
}
