import { useBlocker } from "@tanstack/react-router";
import { type ReactElement, useLayoutEffect, useRef } from "react";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";

/** Asks before the person leaves a page with changes that are not saved. The end of the session never waits. */
export function UnsavedChanges({ unsaved }: { unsaved: boolean }): ReactElement | null {
  // The router takes a new function a moment after the display. Someone who leaves right after a save must not wait for it.
  const current = useRef(unsaved);
  useLayoutEffect(() => {
    current.current = unsaved;
  }, [unsaved]);
  const blocker = useBlocker({
    shouldBlockFn: ({ next }) => current.current && next.pathname !== "/login",
    enableBeforeUnload: () => current.current,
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
