import { useCallback, useRef } from "preact/hooks";

/** Returns a function that never changes and runs the last version of this one. An effect can call it without running again at each render. */
export function useLatest<Arguments extends unknown[], Result>(
  run: (...args: Arguments) => Result,
): (...args: Arguments) => Result {
  const latest = useRef(run);
  latest.current = run;
  return useCallback((...args: Arguments) => latest.current(...args), []);
}
