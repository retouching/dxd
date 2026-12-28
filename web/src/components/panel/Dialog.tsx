import type { ComponentChildren, VNode } from "preact";
import { useId, useLayoutEffect, useRef } from "preact/hooks";

interface DialogProps {
  title: string;
  /** The person pressed Escape. */
  onClose: () => void;
  /** For a list or a long form. */
  wide?: boolean;
  children: ComponentChildren;
}

/** A window above the page. The browser gives the focus back to what opened it. */
export function Dialog({ title, onClose, wide = false, children }: DialogProps): VNode {
  const id = useId();
  const dialog = useRef<HTMLDialogElement>(null);
  useLayoutEffect(() => {
    const element = dialog.current;
    element?.showModal();
    element?.querySelector<HTMLElement>("[data-first]")?.focus();
    return () => element?.close();
  }, []);
  return (
    <dialog
      ref={dialog}
      aria-labelledby={id}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      className={`border-ink bg-paper text-ink backdrop:bg-ink/60 scroller m-auto max-h-[calc(100svh-32px)] w-[calc(100%-16px)] border-2 p-4 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)] min-[480px]:p-5 ${wide ? "max-w-[640px]" : "max-w-[400px]"}`}
    >
      <h2 id={id} className="pixel-16 font-bold wrap-anywhere">
        {title}
      </h2>
      {children}
    </dialog>
  );
}
