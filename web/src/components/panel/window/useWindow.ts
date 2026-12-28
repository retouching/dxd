import type { RefObject } from "preact";
import { useLayoutEffect, useRef } from "preact/hooks";
import { usePlace, useRouter } from "@/router/routerContext";

interface WindowTools {
  /** Leaves the window without any change. */
  close: () => void;
  /** Leaves the window after a change. The heading takes the focus, because what opened the window can be gone. */
  finish: () => void;
}

/** Closes the window above a page. `toPage` goes to the page of a window that a link opened. */
export function useWindow(
  opened: boolean,
  heading: RefObject<HTMLElement | null>,
  toPage: () => Promise<void>,
): WindowTools {
  const router = useRouter();
  const { href, state } = usePlace();
  const finished = useRef(false);

  useLayoutEffect(() => {
    if (!opened && finished.current) {
      finished.current = false;
      heading.current?.focus();
    }
  }, [opened, heading]);

  function close(): boolean {
    if (router.now().href !== href) {
      return false; // the person left while the action was running
    }
    if (state.above) {
      router.back();
    } else {
      toPage().catch(() => undefined);
    }
    return true;
  }

  return {
    close,
    finish: () => {
      finished.current = close();
    },
  };
}
