import type { MockAccount, MockAccounts } from "./accounts";
import { field, type MockAnswer, type MockRequest, ok, refuse, seconds } from "./answer";

/** The code that the app of everyone shows. */
export const APP_CODE = "123456";

/** 20 bytes in base32. */
const SECRET = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP";

const MOST_PASSKEYS = 20;
const MISSING = refuse(404, "not_found", "Not found");
const INVALID = refuse(422, "validation_failed", "Invalid request", { errors: [] });
const ROOT = refuse(403, "root_protected", "The root account is managed from the command line");

/** Routes that an admin can use before the setup of two-factor login. */
const SIGNED_IN = /^(GET \/v1\/me|POST \/v1\/auth\/sudo|\w+ \/v1\/me\/two-factor(\/.+)?)$/;
const BEHIND_SUDO =
  /^(DELETE \/v1\/me|DELETE \/v1\/me\/files|(POST|PATCH|DELETE) \/v1\/me\/(password|two-factor|passkeys)(\/.+)?|\w+ \/v1\/me\/api-key|(POST|PUT|PATCH|DELETE) \/v1\/admin\/accounts(\/.+)?)$/;
const NOT_FOR_ROOT = /^(DELETE \/v1\/me|\w+ \/v1\/me\/(password|two-factor|passkeys)(\/.+)?)$/;

/** People can write a code with spaces. */
function codeOf(body: unknown): string {
  return String(field(body, "code")).replaceAll(/[ -]/g, "");
}

/** Refuses what the server refuses before it looks at the request. */
export function guard(
  { method, path, token = "" }: MockRequest,
  account: MockAccount,
  accounts: MockAccounts,
): MockAnswer | undefined {
  const line = `${method} ${path.split("?")[0]}`;
  const { role = "user", code } = account;
  if (role !== "user" && code === undefined && !SIGNED_IN.test(line)) {
    return refuse(403, "two_factor_required", "Set up two-factor authentication first");
  }
  if (role === "user" && path.startsWith("/v1/admin/")) {
    return refuse(403, "permission_missing", "This account cannot do this");
  }
  if (BEHIND_SUDO.test(line) && !accounts.hasSudo(token)) {
    return refuse(403, "sudo_required", "Confirm your identity first");
  }
  return role === "root" && method !== "GET" && NOT_FOR_ROOT.test(line) ? ROOT : undefined;
}

/** The key of an account comes from its creation date, as in the server. */
export function exampleKey(createdAt: number): string {
  return `dxd_example_${createdAt}`;
}

function recoveryCodes(start: number): MockAnswer {
  const letters = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";
  const codes = Array.from({ length: 10 }, (_, line) =>
    Array.from({ length: 26 }, (_letter, place) =>
      letters.charAt((start + 7 * line + 11 * place + line * place) % letters.length),
    ).join(""),
  );
  return ok({ recovery_codes: codes });
}

type Change = (changes: Partial<MockAccount>, answer?: MockAnswer) => MockAnswer;

/** Answers a request of an account about itself, in the order of docs/api.md. */
export function ownSettings(
  request: MockRequest,
  account: MockAccount,
  accounts: MockAccounts,
): MockAnswer | undefined {
  const { method, path } = request;
  const { username } = account;
  const change: Change = (changes, answer = ok(null)) => {
    accounts.change(username, changes);
    return answer;
  };
  const routes: Readonly<Record<string, () => MockAnswer>> = {
    "POST /v1/auth/sudo": () => confirm(request, account, accounts),
    "DELETE /v1/me": () => {
      accounts.remove(username);
      return ok(null);
    },
    "POST /v1/me/password": () => {
      const password = field(request.body, "password");
      if (typeof password !== "string" || password.length < 8) {
        return INVALID;
      }
      accounts.closeSessions(username, request.token);
      return change({ password });
    },
    "GET /v1/me/api-key": () =>
      account.api_key === undefined
        ? refuse(404, "not_found", "API key not found")
        : ok({ api_key: exampleKey(account.api_key) }),
    "POST /v1/me/api-key": () => {
      const now = seconds();
      return change({ api_key: now }, ok({ api_key: exampleKey(now) }, 201));
    },
    "DELETE /v1/me/api-key": () => change({ api_key: undefined }),
  };
  const route = routes[`${method} ${path}`];
  return route
    ? route()
    : (twoFactor(request, account, change) ?? ownPasskeys(request, account, change));
}

function confirm(
  { token = "", body }: MockRequest,
  { code, password }: MockAccount,
  accounts: MockAccounts,
): MockAnswer {
  if (code !== undefined && codeOf(body) !== code) {
    return refuse(401, "invalid_code", "Wrong code");
  }
  if (code === undefined && field(body, "password") !== password) {
    return refuse(401, "invalid_credentials", "Wrong username or password");
  }
  accounts.openSudo(token);
  return ok({ sudo_until: seconds() + 600 });
}

function twoFactor(
  { method, path, body }: MockRequest,
  { username, code, role, settingUp }: MockAccount,
  change: Change,
): MockAnswer | undefined {
  const site = window.location.hostname;
  const url = `otpauth://totp/${site}:${username}?algorithm=SHA1&digits=6&issuer=${site}&period=30&secret=${SECRET}`;
  switch (`${method} ${path}`) {
    case "POST /v1/me/two-factor/setup":
      return code === undefined
        ? change({ settingUp: true }, ok({ secret: SECRET, url, expires_at: seconds() + 300 }))
        : refuse(409, "two_factor_already_set_up", "Two-factor authentication is already active");
    case "POST /v1/me/two-factor/confirm":
      if (!settingUp) {
        return refuse(409, "two_factor_setup_missing", "Set up two-factor authentication first");
      }
      return codeOf(body) === APP_CODE
        ? change({ settingUp: false, code: APP_CODE }, recoveryCodes(0))
        : refuse(401, "invalid_code", "Wrong code");
    case "POST /v1/me/two-factor/recovery-codes":
      return recoveryCodes(seconds());
    case "DELETE /v1/me/two-factor":
      return role === "admin"
        ? refuse(403, "permission_missing", "Admins need two-factor authentication")
        : change({ code: undefined });
    default:
      return undefined;
  }
}

function ownPasskeys(
  { method, path, body }: MockRequest,
  account: MockAccount,
  change: Change,
): MockAnswer | undefined {
  const { passkeys = [] } = account;
  const name = field(body, "name");
  switch (`${method} ${path}`) {
    case "GET /v1/me/passkeys":
      return ok(passkeys.map((passkey) => ({ last_used_at: null, ...passkey })));
    case "POST /v1/me/passkeys/options":
      return passkeys.length >= MOST_PASSKEYS
        ? refuse(409, "too_many_passkeys", "This account has the maximum number of passkeys")
        : ok({ challenge_token: "new passkey", options: { publicKey: creation(account) } });
    case "POST /v1/me/passkeys": {
      if (typeof name !== "string" || name === "" || field(body, "credential") === undefined) {
        return INVALID;
      }
      const added = { id: `passkey-${passkeys.length + 1}`, name, created_at: seconds() };
      return change({ passkeys: [...passkeys, added] }, ok({ ...added, last_used_at: null }, 201));
    }
    default:
      break;
  }
  const [, id] = /^\/v1\/me\/passkeys\/([^/]+)$/.exec(path) ?? [];
  if (id === undefined) {
    return undefined;
  }
  if (!passkeys.some((passkey) => passkey.id === id)) {
    return MISSING;
  }
  return change({
    passkeys:
      method === "DELETE"
        ? passkeys.filter((passkey) => passkey.id !== id)
        : passkeys.map((passkey) =>
            passkey.id === id ? { ...passkey, name: String(name) } : passkey,
          ),
  });
}

/** What the browser needs to make a passkey. */
function creation({ username, passkeys = [] }: MockAccount): unknown {
  return {
    rp: { id: window.location.hostname, name: window.location.hostname },
    user: { id: "AAAA", name: username, displayName: username },
    challenge: "AAAA",
    pubKeyCredParams: [
      { type: "public-key", alg: -7 },
      { type: "public-key", alg: -257 },
    ],
    timeout: 300_000,
    ...(passkeys.length > 0 && {
      excludeCredentials: passkeys.map(() => ({ id: "AAAA", type: "public-key" })),
    }),
    authenticatorSelection: {
      requireResidentKey: true,
      residentKey: "required",
      userVerification: "required",
    },
  };
}
