import {
  type KeyboardEvent,
  type ReactElement,
  type ReactNode,
  useEffect,
  useId,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { Icon } from "@/components/Icon";
import { SQUARE } from "@/components/panel/look";

interface RowMenuProps {
  /** What the menu is about, such as "More for photo.png". */
  name: string;
  /** A `MenuLink` for each action. */
  children: ReactNode;
}

const MOVES: Readonly<Record<string, (index: number, count: number) => number>> = {
  ArrowDown: (index, count) => (index + 1) % count,
  ArrowUp: (index, count) => (index - 1 + count) % count,
  Home: () => 0,
  End: (_, count) => count - 1,
};

/** The other actions of a row, behind one button. */
export function RowMenu({ name, children }: RowMenuProps): ReactElement {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [above, setAbove] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const list = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    if (open) {
      const bottomOf = (element?: Element | null): number =>
        element?.getBoundingClientRect().bottom ?? window.innerHeight;
      const end = Math.min(window.innerHeight, bottomOf(root.current?.closest("[data-scroll]")));
      const room = end - bottomOf(button.current);
      setAbove(room < (list.current?.offsetHeight ?? 0) + 12);
    }
  }, [open]);

  useEffect(() => {
    if (!open) {
      return;
    }
    list.current?.querySelector<HTMLElement>("[role=menuitem]")?.focus();
    const controller = new AbortController();
    window.addEventListener(
      "pointerdown",
      ({ target }) => {
        if (!(target instanceof Node && root.current?.contains(target))) {
          setOpen(false);
        }
      },
      { signal: controller.signal },
    );
    return () => controller.abort();
  }, [open]);

  function close(): void {
    button.current?.focus();
    setOpen(false);
  }

  function move(event: KeyboardEvent): void {
    if (event.key === "Escape") {
      event.stopPropagation();
      close();
      return;
    }
    if (event.key === "Tab") {
      setOpen(false);
      return;
    }
    const items = [...(list.current?.querySelectorAll<HTMLElement>("[role=menuitem]") ?? [])];
    const focused = document.activeElement;
    const index = focused instanceof HTMLElement ? items.indexOf(focused) : -1;
    const next = MOVES[event.key];
    if (next) {
      event.preventDefault();
      items[next(index, items.length)]?.focus();
    } else if (event.key === " ") {
      event.preventDefault(); // a link only answers to the Enter key
      items[index]?.click();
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
        aria-expanded={open}
        aria-controls={id}
        onClick={() => (open ? close() : setOpen(true))}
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
          onClick={close}
          className={`border-ink bg-paper absolute right-0 z-10 grid min-w-44 border-2 py-1 shadow-[6px_6px_0_var(--color-tile-dark)] ${above ? "bottom-[calc(100%+4px)]" : "top-[calc(100%+4px)]"}`}
        >
          {children}
        </div>
      )}
    </div>
  );
}
