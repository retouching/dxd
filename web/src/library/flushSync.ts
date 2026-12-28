import { options } from "preact";

/** Changes the state of components and updates the page before it returns, so the next line can move the focus to something new. */
export function flushSync(change: () => void): void {
  const { debounceRendering } = options;
  let update: (() => void) | undefined;
  options.debounceRendering = (run) => {
    update = run;
  };
  try {
    change();
    update?.();
  } finally {
    if (debounceRendering) {
      options.debounceRendering = debounceRendering;
    } else {
      delete options.debounceRendering;
    }
  }
}
