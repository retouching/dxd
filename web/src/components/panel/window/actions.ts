// A window of the panel has its own address: the one of its page, its action, then its item. /files/rename/k2m9x4qd7a renames a file.

/** The actions of a page, and whether each one is about an item. */
export type Actions = Readonly<Record<string, "one" | "none" | "any">>;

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
  "api-key": "none",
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

/** The list of the accounts. */
export const SITE_ACCOUNTS_ACTIONS = { new: "none" } as const satisfies Actions;

/** The files or the albums of one account. */
export const ONE_ACTIONS = { delete: "one" } as const satisfies Actions;

/** The files or the albums of everyone. `account` chooses the one whose items to show. */
export const SITE_LIST_ACTIONS = { delete: "one", account: "none" } as const satisfies Actions;

/** Reads the window at the end of an address: its action, then its item. */
export function readWindow<Table extends Actions>(
  actions: Table,
  [action, item, ...more]: readonly string[],
): OpenWindow<keyof Table & string> | undefined {
  const isAction = (name: string): name is keyof Table & string => Object.hasOwn(actions, name);
  if (action === undefined || !isAction(action) || more.length > 0) {
    return undefined;
  }
  const wanted = actions[action];
  const right = wanted === "any" || (wanted === "one") === (item !== undefined);
  return right ? { action, item } : undefined;
}

/** Whether an address can end like this: with nothing, or with a window of the page. */
export function fits(actions: Actions, rest: readonly string[]): boolean {
  return rest.length === 0 || readWindow(actions, rest) !== undefined;
}

/** What a link needs to open a window: the page stays as it is, and the Back button closes the window. */
export const ABOVE = { search: true, still: true, state: { above: true } } as const;

/** What it takes to leave a window that a link from elsewhere opened: its page takes its place. */
export const CLOSED = { search: true, replace: true, still: true } as const;
