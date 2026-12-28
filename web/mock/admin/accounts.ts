import type { MockAccount, MockAccounts } from "../accounts";
import { field, type MockAnswer, type MockRequest, ok, refuse, seconds } from "../answer";
import { type MockLibrary, matches, page } from "../library";

const DAY = 86_400;
const MISSING = refuse(404, "not_found", "Account not found");
const INVALID = refuse(422, "validation_failed", "Invalid request", { errors: [] });
const ROOT = refuse(403, "root_protected", "The root account is managed from the command line");
const TAKEN = refuse(409, "username_taken", "Username already used");

type Change = (next: Partial<MockAccount>) => MockAnswer;

export function idOf({ id, username }: MockAccount): string {
  return id ?? username.toLowerCase();
}

/** Answers a request of an admin about the accounts of the site. */
export function accountRoutes(
  { method, path, body }: MockRequest,
  accounts: MockAccounts,
  library: MockLibrary,
): MockAnswer | undefined {
  const [, id, action = ""] =
    /^\/v1\/admin\/accounts(?:\/([^/?]+)(?:\/([a-z-]+))?)?(?:\?|$)/.exec(path) ?? [];
  if (!path.startsWith("/v1/admin/accounts")) {
    return undefined;
  }
  const describe = (one: MockAccount): unknown => ({
    id: idOf(one),
    username: one.username,
    role: one.role ?? "user",
    two_factor: one.code !== undefined,
    storage_used: library.used(one.username) + (one.elsewhere ?? 0),
    storage_limit: one.storage_limit ?? null,
    blocked: one.blocked ?? null,
    banned: one.banned ?? null,
    created_at: one.created_at ?? seconds() - DAY,
  });

  if (id === undefined) {
    if (method === "GET") {
      const found = accounts.all.filter(({ username }) => matches(path, username));
      const { meta, items } = page(path, found.map(describe));
      return { status: 200, body: { data: items, meta } };
    }
    return create(body, accounts, describe);
  }
  const account = accounts.all.find((candidate) => idOf(candidate) === id);
  if (!account) {
    return MISSING;
  }
  if (method === "GET") {
    return ok(describe(account));
  }
  if (account.role === "root") {
    return ROOT;
  }
  const change: Change = (next) => {
    accounts.change(account.username, { id, ...next });
    return ok(null);
  };
  const routes: Readonly<Record<string, () => MockAnswer>> = {
    "PATCH ": () => edit(body, account, { accounts, library }, change),
    "DELETE ": () => {
      library.deleteFilesOf(account.username);
      accounts.remove(account.username);
      return ok(null);
    },
    "PUT block": () => change({ blocked: { until: untilOf(body) } }),
    "DELETE block": () => change({ blocked: null }),
    "PUT ban": () => {
      accounts.closeSessions(account.username);
      if (field(body, "delete_files") === true) {
        library.deleteFilesOf(account.username);
      }
      return change({ banned: { until: untilOf(body) } });
    },
    "DELETE ban": () => change({ banned: null }),
    "DELETE files": () => {
      library.deleteFilesOf(account.username);
      return ok(null);
    },
    "POST password-reset": () => {
      const code = `reset-${id}`;
      accounts.addReset(code, account.username);
      const [created_at, url] = [seconds(), `${window.location.origin}/reset#${code}`];
      return ok({ url, created_at, expires_at: created_at + DAY }, 201);
    },
    "DELETE two-factor": () => change({ code: undefined }),
    "DELETE passkeys": () => change({ passkeys: [] }),
    "DELETE api-key": () => change({ api_key: undefined }),
  };
  return routes[`${method} ${action}`]?.() ?? MISSING;
}

export function untilOf(body: unknown): number | null {
  const until = field(body, "until");
  return typeof until === "number" ? until : null;
}

interface Choices {
  username: string;
  role: "user" | "admin";
  storage_limit: number | null;
}

/** Reads what an admin chooses, or nothing when the server would refuse it. */
function choicesOf(body: unknown): Choices | undefined {
  const [username, role, limit] = ["username", "role", "storage_limit"].map((name) =>
    field(body, name),
  );
  const valid =
    typeof username === "string" &&
    /^[A-Za-z0-9_-]{3,32}$/.test(username) &&
    (role === "user" || role === "admin") &&
    (limit === null || typeof limit === "number");
  return valid ? { username, role, storage_limit: limit } : undefined;
}

function create(
  body: unknown,
  accounts: MockAccounts,
  describe: (account: MockAccount) => unknown,
): MockAnswer {
  const [choices, password] = [choicesOf(body), field(body, "password")];
  if (!choices || typeof password !== "string" || password.length < 8) {
    return INVALID;
  }
  if (accounts.named(choices.username)) {
    return TAKEN;
  }
  const account = { ...choices, password, created_at: seconds() };
  accounts.add(account);
  return ok(describe(account), 201);
}

function edit(
  body: unknown,
  { username }: MockAccount,
  { accounts, library }: { accounts: MockAccounts; library: MockLibrary },
  change: Change,
): MockAnswer {
  const choices = choicesOf(body);
  if (!choices) {
    return INVALID;
  }
  const other = accounts.named(choices.username);
  if (other && other.username !== username) {
    return TAKEN;
  }
  library.renameOwner(username, choices.username);
  return change(choices);
}
