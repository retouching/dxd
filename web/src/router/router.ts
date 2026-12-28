import type { Api, Site } from "@/api/api";
import type { TextPage } from "@/pages/types";
import { type Address, type Found, find } from "@/router/addresses";
import type { Browser } from "@/router/browser";
import { type Place, type PlaceState, readIndex, readPlace } from "@/router/place";
import {
  loadPanel,
  MISSING,
  type PageModule,
  type PanelModule,
  ROUTES,
  type Route,
} from "@/router/routes";

/** How long the page before stays on the screen while the next one loads its content. */
const PATIENCE = 300;

/** How to go to an address. */
export interface Move {
  /** The search of the address. `true` keeps the one of the page. */
  search?: Readonly<Record<string, string | number>> | true;
  /** Takes the place of the page in the history. */
  replace?: boolean;
  /** Leaves the scroll as it is. */
  still?: boolean;
  state?: PlaceState;
}

/** What is on the screen. */
export interface Shown extends Omit<Found, "path"> {
  place: Place;
  route: Route;
  page: PageModule;
  /** The frame of the panel, around its pages. */
  panel: PanelModule | undefined;
  /** What the panel asked for before it opened. */
  site: Site | undefined;
  text: TextPage | undefined;
  /** The page needs more time, and a message says so. */
  waits: boolean;
  /** The page starts at its top. */
  top: boolean;
}

/** Is asked before somebody leaves the page. It answers true to keep them, and calls `leave` later if they still want to go. */
type Guard = (path: string, leave: () => void) => boolean;

interface Asked {
  code: Promise<[PageModule, PanelModule | undefined]>;
  answers: Promise<[Site | undefined, TextPage | undefined]>;
}

export interface Router {
  api: Api;
  /** Shows the page of the address, then follows the history. It fails when the code of this page does not load. */
  start: () => Promise<void>;
  shown: () => Shown | undefined;
  /** Runs at each change of what is on the screen. */
  onShow: (run: (shown: Shown) => void) => () => void;
  /** Where the browser is. Its page can still be loading. */
  now: () => Place;
  /** The address of a link for the browser. */
  hrefOf: (address: string, search?: Move["search"]) => string;
  go: (address: Address, move?: Move) => Promise<void>;
  /** Opens an address that `now` gave, in the place of the page. */
  goBackTo: (href: string) => Promise<void>;
  back: () => void;
  /** Loads the code of a page that somebody is about to open. */
  prepare: (address: Address) => void;
  /** Says that the address has no page after all. */
  miss: () => Promise<void>;
  guard: (ask: Guard) => () => void;
}

interface RouterOptions {
  api: Api;
  browser: Browser;
  /** The folder of the site in its domain, or nothing. */
  base: string;
}

export function createRouter({ api, browser, base }: RouterOptions): Router {
  let shown: Shown | undefined;
  let draw: ((shown: Shown) => void) | undefined;
  let guard: Guard | undefined;
  let turn = new AbortController(); // ends when somebody opens another page
  let index = readIndex(browser.read().state) ?? 0;
  let expected: "return" | "leave" | undefined; // why the router itself moves in the history

  const now = (): Place => {
    const { href, state } = browser.read();
    return readPlace(href, state, base);
  };

  function show(next: Shown): void {
    shown = next;
    draw?.(next);
  }

  /** What the next page needs, so it is complete when it shows. The first page of a visit does not wait: it shows its mascot, then loads its content by itself. So does a page that the server refused, to say why. */
  async function before<Value>(load: () => Promise<Value>): Promise<Value | undefined> {
    if (!api.started()) {
      return undefined;
    }
    try {
      return await load();
    } catch {
      return undefined;
    }
  }

  async function readSite(): Promise<Site> {
    const [config, account] = await Promise.all([api.config(), api.account()]);
    return { config, account };
  }

  /** Asks at once for the code of a page and for what it needs. The panel stays on the screen from page to page, with what it knows. */
  function request(
    { load, panel, text }: Route,
    old: Shown | undefined,
    signal: AbortSignal,
  ): Asked {
    const site = panel && !old?.panel ? before(readSite) : old?.site;
    return {
      code: Promise.all([load(), panel && loadPanel()]),
      answers: Promise.all([site, text && before(() => api.page(text, signal))]),
    };
  }

  async function open(route: Route, top: boolean): Promise<void> {
    turn.abort();
    turn = new AbortController();
    const { signal } = turn;
    const place = now();
    const { id = "", rest = [] } = find(place.path) ?? {};
    const next = { route, place, id, rest, top };
    const old = shown?.waits ? undefined : shown;
    if (old?.route === route) {
      show({ ...old, ...next });
      return;
    }
    const { code, answers } = request(route, old, signal);
    const late = setTimeout(() => {
      code.then(([page, panel]) => {
        const waiting = page.Waits !== undefined || panel !== old?.panel;
        if (waiting && shown?.place !== place && !signal.aborted) {
          show({ ...next, page, panel, site: undefined, text: undefined, waits: true });
        }
      }, ignore);
    }, PATIENCE);
    try {
      const [page, panel] = await code;
      const [site, text] = await answers;
      if (!signal.aborted) {
        show({ ...next, page, panel, site, text, waits: false });
      }
    } catch (error) {
      if (!shown) {
        throw error;
      }
      reload(signal, place);
    } finally {
      clearTimeout(late);
    }
  }

  /** Loads the site again when the code of a page is gone: a new version of dxd has other files. */
  function reload({ aborted }: AbortSignal, { href }: Place): void {
    if (!aborted) {
      browser.load(`${base}${href}`);
    }
  }

  function routeOf(path: string): Route {
    const found = find(path);
    return found ? ROUTES[found.path] : MISSING;
  }

  function hrefOf(address: string, search?: Move["search"]): string {
    if (search === true) {
      return `${base}${address}${now().search}`;
    }
    const words = Object.entries(search ?? {}).map(([name, value]) => [name, String(value)]);
    return `${base}${address}${words.length > 0 ? `?${new URLSearchParams(words)}` : ""}`;
  }

  function travel(href: string, { replace = false, still = false, state }: Move): Promise<void> {
    const { path } = readPlace(href, null, base);
    function leave(): Promise<void> {
      if (replace || href === browser.read().href) {
        browser.replace(href, { ...state, index });
      } else {
        index += 1;
        browser.push(href, { ...state, index });
      }
      return open(routeOf(path), !still);
    }
    return guard?.(path, () => leave().catch(ignore)) ? Promise.resolve() : leave();
  }

  function follow(): void {
    const { href, state } = browser.read();
    const next = readIndex(state) ?? index + 1;
    if (next !== readIndex(state)) {
      browser.replace(href, { index: next }); // somebody changed the end of the address
    }
    const steps = next - index;
    const reason = expected;
    expected = undefined;
    if (reason === "return") {
      return;
    }
    const { path } = now();
    const leave = (): void => {
      expected = "leave";
      browser.move(steps);
    };
    if (reason !== "leave" && steps !== 0 && guard?.(path, leave)) {
      expected = "return";
      browser.move(-steps);
      return;
    }
    index = next;
    open(routeOf(path), false).catch(ignore);
  }

  return {
    api,
    start: () => {
      const { href, state } = browser.read();
      browser.replace(href, { ...now().state, index: readIndex(state) ?? index });
      browser.listen(follow);
      return open(routeOf(now().path), false);
    },
    shown: () => shown,
    onShow: (run) => {
      draw = run;
      return () => {
        draw = undefined;
      };
    },
    now,
    hrefOf,
    go: (address, move = {}) => travel(hrefOf(address, move.search), move),
    goBackTo: (href) => travel(`${base}${href}`, { replace: true }),
    back: () => browser.move(-1),
    prepare: (address) => {
      const route = routeOf(address);
      Promise.all([route.load(), route.panel && loadPanel()]).catch(ignore);
    },
    miss: () => open(MISSING, true),
    guard: (ask) => {
      guard = ask;
      return () => {
        guard = undefined;
      };
    },
  };
}

function ignore(): void {
  // the page before stays, or the next click tries again
}
