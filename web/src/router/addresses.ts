import {
  ACCOUNT_ACTIONS,
  type Actions,
  ALBUM_ACTIONS,
  ALBUMS_ACTIONS,
  BLOCK_ACTIONS,
  FILE_ACTIONS,
  fits,
  INVITE_ACTIONS,
  ONE_ACTIONS,
  PASSKEY_ACTIONS,
  SITE_ACCOUNT_ACTIONS,
  SITE_ACCOUNTS_ACTIONS,
  SITE_LIST_ACTIONS,
} from "@/components/panel/window/actions";

const ALONE = {} as const satisfies Actions;

/** The paths of the pages, each with the windows that it opens above itself. The first one that fits an address wins. */
const PATHS = {
  "/": ALONE,
  "/login": ALONE,
  "/register": ALONE,
  "/reset": ALONE,
  "/delete": ALONE,
  "/album/:id": ALONE,
  "/faq": ALONE,
  "/privacy": ALONE,
  "/terms": ALONE,
  "/upload-api": ALONE, // never "/api", where the API itself can be
  "/files": FILE_ACTIONS,
  "/albums": ALBUMS_ACTIONS,
  "/albums/:id": ALBUM_ACTIONS,
  "/account/passkeys": PASSKEY_ACTIONS,
  "/account": ACCOUNT_ACTIONS,
  "/admin": ALONE,
  "/admin/files": SITE_LIST_ACTIONS,
  "/admin/albums": SITE_LIST_ACTIONS,
  "/admin/accounts": SITE_ACCOUNTS_ACTIONS,
  "/admin/accounts/:id/files": ONE_ACTIONS,
  "/admin/accounts/:id/albums": ONE_ACTIONS,
  "/admin/accounts/:id": SITE_ACCOUNT_ACTIONS,
  "/admin/invites": INVITE_ACTIONS,
  "/admin/blocks": BLOCK_ACTIONS,
  "/admin/storages": ALONE,
  "/admin/pages": ALONE,
  "/admin/pages/:id": ALONE,
  "/admin/settings": ALONE,
} as const satisfies Readonly<Record<string, Actions>>;

export type Path = keyof typeof PATHS;

type Filled<Text extends string> = Text extends `${infer Start}:id${infer End}`
  ? `${Start}${string}${End}`
  : Text;

type Windows<Table extends Actions> = {
  [Action in keyof Table & string]: Table[Action] extends "one"
    ? `/${Action}/${string}`
    : Table[Action] extends "none"
      ? `/${Action}`
      : `/${Action}` | `/${Action}/${string}`;
}[keyof Table & string];

/** Every address that a link can have. */
export type Address = {
  [Name in Path]: Filled<Name> | `${Filled<Name>}${Windows<(typeof PATHS)[Name]>}`;
}[Path];

export interface Found {
  path: Path;
  /** What the address has in the place of `:id`, or nothing. */
  id: string;
  /** The end of the address, which names a window: its action, then its item. */
  rest: readonly string[];
}

const isPath = (name: string): name is Path => Object.hasOwn(PATHS, name);
const partsOf = (path: string): readonly string[] => path.split("/").filter(Boolean);

/** Finds the page of an address. */
export function find(address: string): Found | undefined {
  const parts = partsOf(address);
  for (const path of Object.keys(PATHS).filter(isPath)) {
    const names = partsOf(path);
    const rest = parts.slice(names.length);
    const same = names.every(
      (name, index) => name === parts[index] || (name === ":id" && parts[index]),
    );
    if (same && fits(PATHS[path], rest)) {
      return { path, id: parts[names.indexOf(":id")] ?? "", rest };
    }
  }
  return undefined;
}
