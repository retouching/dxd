import type { VNode } from "preact";
import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { useRouter } from "@/router/routerContext";

/** Asks before the person leaves a page with changes that are not saved. The end of the session never waits. */
export function UnsavedChanges({ unsaved }: { unsaved: boolean }): VNode | null {
  const { guard } = useRouter();
  const [asked, setAsked] = useState<{ leave: () => void }>();
  const current = useRef(unsaved); // someone who leaves right after a save must not wait for the next render
  useLayoutEffect(() => {
    current.current = unsaved;
  }, [unsaved]);
  useLayoutEffect(
    () =>
      guard((path, leave) => {
        const stays = current.current && path !== "/login";
        if (stays) {
          setAsked({ leave });
        }
        return stays;
      }),
    [guard],
  );
  useEffect(() => {
    function ask(event: BeforeUnloadEvent): void {
      if (current.current) {
        event.preventDefault();
      }
    }
    window.addEventListener("beforeunload", ask);
    return () => window.removeEventListener("beforeunload", ask);
  }, []);
  if (!asked) {
    return null;
  }
  return (
    <ConfirmDialog
      title="Leave without saving?"
      text="The changes of this page are lost."
      button="Leave"
      running="Leaving…"
      action={() => {
        asked.leave();
        return Promise.resolve();
      }}
      onClose={() => setAsked(undefined)}
    />
  );
}
