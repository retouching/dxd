/** The part of a browser that the router uses. The tests give another one. */
export interface Browser {
  /** The path of the address and what follows it, and what the router left with it. */
  read: () => { href: string; state: unknown };
  push: (href: string, state: object) => void;
  replace: (href: string, state: object) => void;
  /** Moves in the history. The answer comes to `listen`. */
  move: (steps: number) => void;
  /** Runs each time the person moves in the history or changes the end of the address. */
  listen: (run: () => void) => void;
  /** Loads the whole site again, at this address. */
  load: (href: string) => void;
}

export const thisBrowser: Browser = {
  read: () => {
    const { pathname, search, hash } = window.location;
    return { href: `${pathname}${search}${hash}`, state: window.history.state };
  },
  push: (href, state) => window.history.pushState(state, "", href),
  replace: (href, state) => window.history.replaceState(state, "", href),
  move: (steps) => window.history.go(steps),
  listen: (run) => window.addEventListener("popstate", run),
  load: (href) => window.location.assign(href),
};
