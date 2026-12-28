// A window of the panel has its own address: the one of its page, its action, then its item. /files/rename/k2m9x4qd7a renames a file.

declare module "@tanstack/react-router" {
  interface HistoryState {
    /** The page before this one in the history is the same page, without its window. */
    above?: true;
  }
}

/** The actions of a page, and whether each one is about an item. */
type Actions = Readonly<Record<string, "one" | "none" | "any">>;

/** What is open above a page. */
export interface OpenWindow<Action extends string> {
  action: Action;
  /** The ID of its item. */
  item?: string | undefined;
}

export const FILE_ACTIONS = {
  rename: "one",
  password: "one",
  public: "one",
  album: "any", // without an item, it is about the chosen files
  delete: "any",
} as const satisfies Actions;

export const ALBUMS_ACTIONS = {
  new: "none",
  rename: "one",
  password: "one",
  public: "one",
  delete: "one",
} as const satisfies Actions;

export const ALBUM_ACTIONS = {
  add: "none",
  "take-out": "one",
  rename: "none",
  password: "none",
  public: "none",
  delete: "none",
} as const satisfies Actions;

export const ACCOUNT_ACTIONS = {
  password: "none",
  "two-factor": "none",
  sharex: "none",
  "delete-files": "none",
  delete: "none",
} as const satisfies Actions;

export const PASSKEY_ACTIONS = {
  new: "none",
  rename: "one",
  remove: "one",
} as const satisfies Actions;

export const SITE_ACCOUNT_ACTIONS = {
  edit: "none",
  password: "none",
  "two-factor": "none",
  passkeys: "none",
  "api-key": "none",
  block: "none",
  unblock: "none",
  ban: "none",
  unban: "none",
  "delete-files": "none",
  delete: "none",
} as const satisfies Actions;

export const INVITE_ACTIONS = { new: "none", revoke: "one" } as const satisfies Actions;

export const BLOCK_ACTIONS = { new: "none", remove: "one" } as const satisfies Actions;

/** Reads the end of an address. The ones that it refuses lead to no page. */
export function readWindow<Table extends Actions>(
  actions: Table,
): (params: {
  action: string;
  item?: string | undefined;
}) => false | OpenWindow<keyof Table & string> {
  const isAction = (name: string): name is keyof Table & string => Object.hasOwn(actions, name);
  return ({ action, item }) => {
    if (!isAction(action)) {
      return false;
    }
    const wanted = actions[action];
    const right = wanted === "any" || (wanted === "one") === (item !== undefined);
    return right && { action, item };
  };
}

/** What a link needs to open a window: the page stays as it is, and the Back button closes the window. */
export const ABOVE = { search: true, resetScroll: false, state: { above: true } } as const;
