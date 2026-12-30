import { act, render, screen } from "@testing-library/preact";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import type { VNode } from "preact";
import { vi } from "vitest";
import type { SavedSession, SessionStore } from "@/account/store";
import { type Api, createApi } from "@/api/api";
import type { Browser } from "@/router/browser";
import { createRouter, type Router } from "@/router/router";
import { PlaceContext, RouterContext } from "@/router/routerContext";
import { Site } from "@/router/Site";
import { MockApi, type MockOptions } from "../../mock/api";
import { mockNetwork } from "../../mock/network";

export const ADDRESS = "https://api.example.com";

/** Keeps a session until the end of the test. The end-to-end tests check the one of the browser. */
export function memoryStore(): SessionStore {
  let saved: SavedSession | null = null;
  return {
    read: () => Promise.resolve(saved),
    write: (session) => {
      saved = session;
      return Promise.resolve();
    },
    clear: () => {
      saved = null;
      return Promise.resolve();
    },
  };
}

// The answer of a real server takes time. With one that comes at once, a test that forgets to wait for it passes on a fast machine, and fails on
// a busy one. Here every page waits for its answers, so it fails everywhere.
const LATE = 100;
const wait = globalThis.setTimeout; // the real one, even when a test has fake timers

/** What a page waits before each answer of the API. */
export function answerLate(): Promise<void> {
  return new Promise((resolve) => {
    wait(resolve, LATE);
  });
}

/** A client of the API, connected to a mock until the end of the test. */
export function connect(
  options: MockOptions = {},
  store = memoryStore(),
  delay = (): Promise<void> => Promise.resolve(),
): { api: Api; mock: MockApi } {
  const mock = new MockApi(options);
  const network = mockNetwork(mock, { address: ADDRESS, delay });
  vi.stubGlobal("fetch", network.fetch);
  vi.stubGlobal("XMLHttpRequest", network.XMLHttpRequest);
  return { api: createApi(ADDRESS, store), mock };
}

/** A history that starts at this address. It lasts until the end of the test. */
export function memoryBrowser(first: string): Browser & { loaded: readonly string[] } {
  const entries: { href: string; state: unknown }[] = [{ href: first, state: null }];
  const loaded: string[] = [];
  let index = 0;
  let follow = (): void => undefined;
  return {
    loaded,
    read: () => entries[index] ?? { href: first, state: null },
    push: (href, state) => {
      index += 1;
      entries.splice(index, entries.length, { href, state });
    },
    replace: (href, state) => {
      entries[index] = { href, state };
    },
    move: (steps) => {
      index = Math.min(Math.max(index + steps, 0), entries.length - 1);
      follow();
    },
    listen: (run) => {
      follow = run;
    },
    load: (href) => {
      loaded.push(href);
    },
  };
}

interface OpenSite {
  user: UserEvent;
  mock: MockApi;
  /** Goes to another address of the site. */
  go: (address: string) => void;
  /** Presses the Back button of the browser. */
  back: () => void;
  /** The path of the page. */
  path: () => string;
}

/** Opens an address of the whole site. */
export function openSite(
  address: string,
  options: MockOptions = {},
  prepare?: (mock: MockApi) => void,
  /** Waits before each answer. */
  delay = answerLate,
): OpenSite {
  const { api, mock } = connect(options, memoryStore(), delay);
  prepare?.(mock);
  const browser = memoryBrowser(address);
  const router = createRouter({ api, browser, base: "" });
  render(<Site router={router} />);
  act(() => start(router));
  /** What a link does, for any address. */
  function go(next: string): void {
    browser.push(next, {});
    browser.move(0);
  }
  return {
    user: userEvent.setup(),
    mock,
    go: (next) => act(() => go(next)),
    back: () => act(() => browser.move(-1)),
    path: () => router.now().path,
  };
}

function start(router: Router): void {
  router.start().catch((error: unknown) => {
    throw error;
  });
}

/** Shows one page of the site without its route. */
export async function showPage(page: VNode): Promise<UserEvent> {
  const router = createRouter({
    api: createApi(ADDRESS, memoryStore()),
    browser: memoryBrowser("/"),
    base: "",
  });
  render(
    <RouterContext value={router}>
      <PlaceContext value={router.now()}>{page}</PlaceContext>
    </RouterContext>,
  );
  await screen.findByRole("main");
  return userEvent.setup();
}
