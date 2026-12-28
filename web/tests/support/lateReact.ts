// React runs its effects and the next render a moment after it changes the page. How long depends on the machine: a test that checks
// their result without waiting passes on a fast one, and fails on a busy one. Here they are always late, so it fails everywhere.
const LATE = 8;
const wait = globalThis.setTimeout; // the real one, even when a test has fake timers
let waiting = 0;

Object.defineProperty(globalThis, "setImmediate", {
  value: (run: () => void) => {
    waiting += 1;
    wait(() => {
      waiting -= 1;
      run();
    }, LATE);
  },
  configurable: true,
  writable: true,
});

/** Lets React end its work. Without it, the work goes on after the last test, when there is no page any more. */
export async function endReact(): Promise<void> {
  while (waiting > 0) {
    await new Promise<void>((resolve) => wait(resolve, 1));
  }
}
