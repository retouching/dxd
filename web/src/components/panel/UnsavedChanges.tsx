import { useBlocker } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";

/** Asks before the person leaves a page with changes that are not saved. The end of the session never waits. */
export function UnsavedChanges({ unsaved }: { unsaved: boolean }): ReactElement | null {
  const blocker = useBlocker({
    shouldBlockFn: ({ next }) => unsaved && next.pathname !== "/login",
    enableBeforeUnload: unsaved,
    withResolver: true,
  });
  if (blocker.status !== "blocked") {
    return null;
  }
  return (
    <ConfirmDialog
      title="Leave without saving?"
      text="The changes of this page are lost."
      button="Leave"
      running="Leaving…"
      action={() => {
        blocker.proceed();
        return Promise.resolve();
      }}
      onClose={blocker.reset}
    />
  );
}
