import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { act, render, screen } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import type { ReactElement } from "react";
import { vi } from "vitest";
import type { SavedSession, SessionStore } from "@/account/store";
import { type Api, createApi } from "@/api/api";
import { routeTree } from "@/routeTree.gen";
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
  delay?: () => Promise<void>,
): OpenSite {
  const { api, mock } = connect(options, memoryStore(), delay);
  prepare?.(mock);
  const history = createMemoryHistory({ initialEntries: [address] });
  render(<RouterProvider router={createRouter({ routeTree, history, context: { api } })} />);
  return {
    user: userEvent.setup(),
    mock,
    go: (next) => act(() => history.push(next)),
    back: () => act(() => history.back()),
    path: () => history.location.pathname,
  };
}

/** Shows one page of the site without its route. */
export async function showPage(page: ReactElement): Promise<UserEvent> {
  const root = createRootRoute({ component: () => page });
  const history = createMemoryHistory();
  render(<RouterProvider router={createRouter({ routeTree: root, history })} />);
  await screen.findByRole("main");
  return userEvent.setup();
}
