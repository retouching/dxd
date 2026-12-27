import { type KeyboardEvent, type ReactElement, useEffect, useId, useRef, useState } from "react";
import { Icon } from "@/components/Icon";
import { SQUARE } from "@/components/panel/look";

export interface MenuItem {
  label: string;
  /** Something is lost after it. */
  danger?: true;
  onSelect: () => void;
}

interface RowMenuProps {
  /** What the menu is about, such as "More for photo.png". */
  name: string;
  items: readonly MenuItem[];
}

const MOVES: Readonly<Record<string, (index: number, count: number) => number>> = {
  ArrowDown: (index, count) => (index + 1) % count,
  ArrowUp: (index, count) => (index - 1 + count) % count,
  Home: () => 0,
  End: (_, count) => count - 1,
};

/** The other actions of a row, behind one button. */
export function RowMenu({ name, items }: RowMenuProps): ReactElement {
  const id = useId();
  const [open, setOpen] = useState<"below" | "above">();
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    list.current?.querySelector("button")?.focus();
    const controller = new AbortController();
    window.addEventListener(
      "pointerdown",
      ({ target }) => {
        if (!(target instanceof Node && root.current?.contains(target))) {
          setOpen(undefined);
        }
      },
      { signal: controller.signal },
    );
    return () => controller.abort();
  }, [open]);

  function show(): void {
    const room = window.innerHeight - (button.current?.getBoundingClientRect().bottom ?? 0);
    setOpen(room < 44 * items.length + 24 ? "above" : "below");
  }

  function close(): void {
    button.current?.focus();
    setOpen(undefined);
  }

  function move(event: KeyboardEvent): void {
    if (event.key === "Escape") {
      event.stopPropagation();
      close();
      return;
    }
    if (event.key === "Tab") {
      setOpen(undefined);
      return;
    }
    const next = MOVES[event.key];
    const buttons: Element[] = [...(list.current?.querySelectorAll("button") ?? [])];
    if (next) {
      event.preventDefault();
      const index = document.activeElement ? buttons.indexOf(document.activeElement) : -1;
      const item = buttons[next(index, buttons.length)];
      if (item instanceof HTMLElement) {
        item.focus();
      }
    }
  }

  return (
    <div ref={root} className="relative">
      <button
        ref={button}
        type="button"
        aria-label={name}
        title="More"
        aria-haspopup="menu"
        aria-expanded={open !== undefined}
        aria-controls={id}
        onClick={() => (open ? close() : show())}
        className={SQUARE}
      >
        <Icon name="more" />
      </button>
      {open && (
        <div
          ref={list}
          id={id}
          role="menu"
          aria-label={name}
          tabIndex={-1}
          onKeyDown={move}
          className={`border-ink bg-paper absolute right-0 z-10 grid min-w-44 border-2 py-1 shadow-[6px_6px_0_var(--color-tile-dark)] ${open === "below" ? "top-[calc(100%+4px)]" : "bottom-[calc(100%+4px)]"}`}
        >
          {items.map(({ label, danger, onSelect }) => (
            <button
              key={label}
              type="button"
              role="menuitem"
              tabIndex={-1}
              onClick={() => {
                close();
                onSelect();
              }}
              className={`hover:bg-tile focus-visible:bg-tile px-3 py-1.5 text-left whitespace-nowrap focus-visible:shadow-none focus-visible:-outline-offset-2 pointer-coarse:py-2.5 ${danger ? "text-alert font-bold" : ""}`}
            >
              {label}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}
