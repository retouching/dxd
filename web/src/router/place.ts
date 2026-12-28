/** What the history keeps with an address. */
export interface PlaceState {
  /** The page before this one in the history is the same page, without its window. */
  above?: boolean;
  /** The page of the panel that opens after a login. */
  next?: string;
}

/** Where somebody is on the site. */
export interface Place {
  /** The path, without the folder of the site. */
  path: string;
  search: string;
  /** What follows the `#`. */
  hash: string;
  /** All of them. */
  href: string;
  state: PlaceState;
}

const ANYWHERE = "http://site";

/** Reads an address of the browser. `base` is the folder of the site in its domain, or nothing. */
export function readPlace(address: string, state: unknown, base: string): Place {
  const { pathname, search, hash } = new URL(address, ANYWHERE);
  const inside = pathname === base || pathname.startsWith(`${base}/`);
  const path = (inside ? pathname.slice(base.length) : pathname).replace(/\/+$/, "") || "/";
  return {
    path,
    search,
    hash: hash.slice(1),
    href: `${path}${search}${hash}`,
    state: {
      above: read(state, "above") === true,
      ...withNext(read(state, "next")),
    },
  };
}

/** How many pages come before this one in the history. Another address typed by hand has no number. */
export function readIndex(state: unknown): number | undefined {
  const index = read(state, "index");
  return typeof index === "number" ? index : undefined;
}

function read(state: unknown, name: string): unknown {
  return typeof state === "object" && state !== null ? Reflect.get(state, name) : undefined;
}

function withNext(next: unknown): Pick<PlaceState, "next"> {
  return typeof next === "string" ? { next } : {};
}
