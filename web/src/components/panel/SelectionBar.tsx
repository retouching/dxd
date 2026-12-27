import type { ReactElement } from "react";
import { Icon } from "@/components/Icon";
import { panelButton, SQUARE } from "@/components/panel/look";

export interface SelectionAction {
  label: string;
  onClick: () => void;
}

interface SelectionBarProps {
  count: number;
  actions: readonly SelectionAction[];
  /** Chooses nothing. */
  onStop: () => void;
}

/** What to do with the chosen items, on a large screen. `SelectionFoot` does it on a phone. */
export function SelectionBar({ count, actions, onStop }: SelectionBarProps): ReactElement {
  return (
    <div className="border-ink bg-tile -my-1.5 flex grow items-center gap-2 border-2 py-1 pr-1 pl-2.5 max-[719px]:hidden">
      <p role="status" className="mr-auto font-bold">
        {count} chosen
      </p>
      <Actions count={count} actions={actions} />
      <button
        type="button"
        aria-label="Choose nothing"
        title="Choose nothing"
        onClick={onStop}
        className={SQUARE}
      >
        <Icon name="cross" />
      </button>
    </div>
  );
}

/** The same buttons at the bottom of a phone, where a thumb reaches them. */
export function SelectionFoot({ count, actions }: Omit<SelectionBarProps, "onStop">): ReactElement {
  return (
    <div className="border-ink bg-paper fixed inset-x-0 bottom-0 z-10 grid auto-cols-fr grid-flow-col gap-2 border-t-2 px-3.5 pt-2.5 pb-[calc(10px+env(safe-area-inset-bottom))] min-[720px]:hidden [&_button]:px-1">
      <Actions count={count} actions={actions} />
    </div>
  );
}

function Actions({ count, actions }: Omit<SelectionBarProps, "onStop">): ReactElement[] {
  return actions.map(({ label, onClick }) => (
    <button
      key={label}
      type="button"
      disabled={count === 0}
      onClick={onClick}
      className={panelButton("other")}
    >
      {label}
    </button>
  ));
}
