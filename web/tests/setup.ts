import { endReact } from "./support/lateReact"; // before React, which keeps the function that it replaces
import "@testing-library/jest-dom/vitest";
import { cleanup, configure } from "@testing-library/react";
import { afterEach } from "vitest";

// Long enough for a busy machine. A test that passes does not wait for it.
configure({ asyncUtilTimeout: 10_000 });

// `connect` gives a network to one test. A request that comes after its end reaches this one, and never a real server.
const network = {
  fetch: () => Promise.reject(new TypeError("The tests have no network.")),
  XMLHttpRequest: class {
    constructor() {
      throw new TypeError("The tests have no network.");
    }
  },
};
for (const [name, value] of Object.entries(network)) {
  Object.defineProperty(globalThis, name, { value, configurable: true, writable: true });
}

afterEach(async () => {
  cleanup();
  await endReact();
});
