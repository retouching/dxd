import { options } from "preact";

// Preact runs its effects and the next render a moment after a change. How long depends on the machine: a test that checks their result
// without waiting passes on a fast one, and fails on a busy one. Here they are always late, so it fails everywhere.
const LATE = 8;
const wait = globalThis.setTimeout; // the real one, even when a test has fake timers
let waiting = 0;

function runLate(run: () => void): void {
  waiting += 1;
  wait(() => {
    waiting -= 1;
    run();
  }, LATE);
}

options.debounceRendering = runLate;
options.requestAnimationFrame = runLate;

/** Lets Preact end its work. Without it, the work goes on after the last test, when there is no page any more. */
export async function endPreact(): Promise<void> {
  while (waiting > 0) {
    await new Promise<void>((resolve) => wait(resolve, 1));
  }
}
