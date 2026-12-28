import type { RefObject } from "preact";
import { useLayoutEffect } from "preact/hooks";

/** How far a key goes, from the area that scrolls. */
const KEYS: Readonly<Record<string, (area: Element) => number>> = {
  ArrowDown: () => 40,
  ArrowUp: () => -40,
  PageDown: ({ clientHeight }) => 0.875 * clientHeight,
  PageUp: ({ clientHeight }) => -0.875 * clientHeight,
  End: ({ scrollHeight }) => scrollHeight,
  Home: ({ scrollHeight }) => -scrollHeight,
};

/** Lets the keyboard scroll an area while the focus is somewhere else, as it scrolls a whole page. */
export function useScrollKeys(ref: RefObject<HTMLElement | null>): void {
  useLayoutEffect(() => {
    function scroll(event: KeyboardEvent): void {
      const [area, far, { target }] = [ref.current, KEYS[event.key], event];
      const modified = event.altKey || event.ctrlKey || event.metaKey || event.shiftKey;
      if (!area || !far || modified || event.defaultPrevented || !(target instanceof Element)) {
        return;
      }
      if (!area.contains(target) && !target.closest("input, select, textarea, dialog")) {
        area.scrollBy({ top: far(area) });
      }
    }
    window.addEventListener("keydown", scroll);
    return () => window.removeEventListener("keydown", scroll);
  }, [ref]);
}
