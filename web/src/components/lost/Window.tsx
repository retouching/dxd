import type { ComponentChildren, Ref, VNode } from "preact";
import { buttonLook } from "@/components/buttonLook";
import { TITLE } from "@/components/lost/title";

export interface WindowControls {
  onClose: () => void;
  closeButton: Ref<HTMLButtonElement>;
}

interface WindowProps extends WindowControls {
  /** Covers the title, to move the window. */
  handle?: ComponentChildren;
  className: string;
  children: ComponentChildren;
}

export function Window({ onClose, closeButton, handle, className, children }: WindowProps): VNode {
  return (
    <section
      aria-labelledby="window-title"
      className={`border-ink bg-paper relative w-full border-2 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)] ${className}`}
    >
      <div className="bg-accent-ink text-paper border-ink relative flex items-center justify-between gap-2 border-b-2 p-1 pl-3">
        <h1 id="window-title" className="font-bold">
          {TITLE}
        </h1>
        {handle}
        <button
          ref={closeButton}
          type="button"
          onClick={onClose}
          aria-label="Close this window, which opens another one"
          className={`${buttonLook("other")} relative grid size-7 shrink-0 place-items-center pointer-coarse:size-10`}
        >
          <span aria-hidden="true" className="pixel-cross size-2.5" />
        </button>
      </div>
      {children}
    </section>
  );
}
