import type { ComponentChildren, VNode } from "preact";
import { useCallback, useState } from "preact/hooks";
import { Dialog } from "@/components/panel/Dialog";
import { panelButton } from "@/components/panel/look";
import { useLoad } from "@/library/useLoad";

interface SubjectProps<Item> {
  /** The item, when the page has it. */
  item: Item | undefined;
  /** Asks the server for it, when the page does not have it. */
  load: (signal: AbortSignal) => Promise<Item>;
  onClose: () => void;
  children: (item: Item) => ComponentChildren;
}

/** Finds the item of a window. It stays the same until the window closes, even when the page loses it. */
export function Subject<Item>({
  item,
  children,
  ...missing
}: SubjectProps<Item>): ComponentChildren {
  const [kept] = useState(item);
  return kept === undefined ? <Missing {...missing}>{children}</Missing> : children(kept);
}

function Missing<Item>({
  load,
  onClose,
  children,
}: Omit<SubjectProps<Item>, "item">): VNode | null {
  const [first] = useState(() => load);
  const { state } = useLoad(useCallback((signal: AbortSignal) => first(signal), [first]));
  switch (state.status) {
    case "loading":
      return null; // the page is visible
    case "ready":
      return <>{children(state.value)}</>;
    case "failed":
      return (
        <Dialog title="This link does not work" onClose={onClose}>
          <p role="alert" className="mt-2">
            {state.reason}
          </p>
          <button type="button" onClick={onClose} className={`${panelButton("other")} mt-4 w-full`}>
            Close
          </button>
        </Dialog>
      );
  }
}
