import type { Account } from "@/account/types";
import type { SiteConfig } from "@/upload/types";
import { field, type MockAnswer, type MockRequest, ok, refuse, seconds } from "./answer";

export interface MockPasskey {
  id: string;
  name: string;
  created_at: number;
  last_used_at?: number;
}

export interface MockSanction {
  until: number | null;
}

export interface MockAccount {
  /** The username, without one. */
  id?: string;
  username: string;
  password: string;
  /** Asked after the password, for an account with two-factor authentication. */
  code?: string | undefined;
  /** It has a secret for its app, which no code has confirmed. */
  settingUp?: boolean;
  passkeys?: readonly MockPasskey[];
  /** When its API key was created. */
  api_key?: number | undefined;
  role?: Account["role"];
  /** The storage that it can use. */
  storage_limit?: number | null;
  /** The size of its files that the mock does not list. */
  elsewhere?: number;
  blocked?: MockSanction | null;
  banned?: MockSanction | null;
  created_at?: number;
}

export interface MockInvite {
  id: string;
  code: string;
  created_at: number;
  expires_at: number;
}

const INVITE_LIFE = 15 * 86_400;

/** The logins of docs/api.md. The first account is the one of the passkey. */
export class MockAccounts {
  #accounts: readonly MockAccount[];
  /** The invites that nobody used, the most recent first. */
  invites: readonly MockInvite[] = [];
  /** The username of each reset link that nobody used. */
  readonly #resets: Map<string, string>;
  /** The number of the first session that is still open, for each username. */
  readonly #ended = new Map<string, number>();
  /** The username of each access token. */
  readonly #opened = new Map<string, string>();
  /** The access tokens whose owner has confirmed who they are. */
  readonly #sudo = new Set<string>();
  readonly #proofs = new Set<string>();
  #count = 0;

  constructor(
    accounts: readonly MockAccount[],
    invites: readonly Partial<MockInvite>[],
    resets: Readonly<Record<string, string>>,
  ) {
    this.#accounts = accounts;
    for (const invite of invites.toReversed()) {
      this.addInvite(invite);
    }
    this.#resets = new Map(Object.entries(resets));
  }

  /** Every account, in the order of the list of admins. */
  get all(): readonly MockAccount[] {
    return this.#accounts;
  }

  add(account: MockAccount): void {
    this.#accounts = [account, ...this.#accounts];
  }

  addInvite({ created_at: created = seconds(), ...invite }: Partial<MockInvite> = {}): MockInvite {
    this.#count += 1;
    const added = {
      id: `invite-${this.#count}`,
      code: `INVITE${this.#count}`,
      created_at: created,
      expires_at: created + INVITE_LIFE,
      ...invite,
    };
    this.invites = [added, ...this.invites];
    return added;
  }

  cancelInvite(id: string): boolean {
    const before = this.invites.length;
    this.invites = this.invites.filter((invite) => invite.id !== id);
    return this.invites.length < before;
  }

  /** Lets a code change the password of an account. */
  addReset(code: string, username: string): void {
    this.#resets.set(code, username);
  }

  /** The account of an access token. */
  of(token: string | undefined): MockAccount | undefined {
    return this.named(this.#opened.get(token ?? ""));
  }

  /** Ends the access tokens, as time does. */
  expire(): void {
    this.#opened.clear();
  }

  hasSudo(token: string): boolean {
    return this.#sudo.has(token);
  }

  openSudo(token: string): void {
    this.#sudo.add(token);
  }

  change(username: string, changes: Partial<MockAccount>): void {
    this.#accounts = this.#accounts.map((account) =>
      account.username === username ? { ...account, ...changes } : account,
    );
  }

  remove(username: string): void {
    this.closeSessions(username);
    this.#accounts = this.#accounts.filter((account) => account.username !== username);
  }

  /** Closes the sessions of an account. The one of the token stays. */
  closeSessions(username: string, kept?: string): void {
    this.#ended.set(username, Number(kept?.split("-")[1] ?? this.#count + 1));
    for (const [token, owner] of this.#opened) {
      if (owner === username && token !== kept) {
        this.#opened.delete(token);
      }
    }
  }

  /** Creates an account, in the order of the checks of the server. */
  register({ body }: MockRequest, mode: SiteConfig["registration_mode"]): MockAnswer {
    const [username, password] = [field(body, "username"), field(body, "password")];
    if (
      typeof username !== "string" ||
      !/^[A-Za-z0-9_-]{3,32}$/.test(username) ||
      typeof password !== "string" ||
      password.length < 8
    ) {
      return refuse(422, "validation_failed", "Invalid request", { errors: [] });
    }
    const invite = String(field(body, "invite") ?? "");
    if (mode === "disabled" || (mode === "invite" && !invite)) {
      return refuse(403, "registration_closed", "Registration is closed");
    }
    if (mode === "invite" && !this.invites.some(({ code }) => code === invite)) {
      return refuse(404, "link_invalid", "This link is invalid or expired");
    }
    if (this.named(username)) {
      return refuse(409, "username_taken", "This username is taken");
    }
    this.invites = this.invites.filter(({ code }) => code !== invite);
    this.#accounts = [...this.#accounts, { username, password }];
    return ok({ id: `account ${username}`, username }, 201);
  }

  /** Changes the password of the account of a link, and closes its sessions. */
  resetPassword({ body }: MockRequest): MockAnswer {
    const [code, password] = [String(field(body, "code")), field(body, "password")];
    if (typeof password !== "string" || password.length < 8) {
      return refuse(422, "validation_failed", "Invalid request", { errors: [] });
    }
    const account = this.named(this.#resets.get(code));
    if (!account) {
      return refuse(404, "link_invalid", "This link is invalid or expired");
    }
    this.#resets.delete(code);
    this.change(account.username, { password });
    this.closeSessions(account.username);
    return ok(null);
  }

  logIn(request: MockRequest): MockAnswer {
    const { body } = request;
    const account = this.named(field(body, "username"));
    if (!account || account.password !== field(body, "password")) {
      return refuse(401, "invalid_credentials", "Wrong username or password");
    }
    if (account.banned) {
      return refuse(403, "account_banned", "This account is banned", account.banned);
    }
    return this.#proved(request, () =>
      account.code === undefined
        ? this.#open(account)
        : ok({ challenge_token: account.username, challenge_expires_at: seconds() + 300 }),
    );
  }

  confirm(request: MockRequest): MockAnswer {
    const account = this.named(field(request.body, "challenge_token"));
    if (!account) {
      return refuse(401, "challenge_invalid", "This step expired, start again");
    }
    return this.#proved(request, () =>
      account.code === field(request.body, "code")
        ? this.#open(account)
        : refuse(401, "invalid_code", "Wrong code"),
    );
  }

  startPasskey(): MockAnswer {
    const publicKey = {
      challenge: "AAAA",
      timeout: 300_000,
      rpId: window.location.hostname,
      userVerification: "required",
    };
    return ok({ challenge_token: "passkey", options: { publicKey } });
  }

  endPasskey(request: MockRequest): MockAnswer {
    const [account] = this.#accounts;
    return account && field(request.body, "credential") !== undefined
      ? this.#proved(request, () => this.#open(account))
      : refuse(401, "passkey_refused", "Passkey refused");
  }

  /** A refresh token ends with the name of its account, so a session works after a reload of the page. */
  renew(request: MockRequest): MockAnswer {
    const token = String(field(request.body, "refresh_token"));
    const [, number, username] = /^refresh-(\d+) (.+)$/.exec(token) ?? [];
    const account = this.named(username);
    return account && Number(number) >= (this.#ended.get(account.username) ?? 0)
      ? this.#proved(request, () => this.#open(account))
      : refuse(401, "refresh_refused", "Log in again");
  }

  logOut({ token = "" }: MockRequest): MockAnswer {
    return this.#opened.delete(token)
      ? ok(null)
      : refuse(401, "unauthenticated", "Invalid session");
  }

  named(username: unknown): MockAccount | undefined {
    const key = String(username).toLowerCase();
    return this.#accounts.find((account) => account.username.toLowerCase() === key);
  }

  /** Answers a request whose proof is for its address, and new. */
  #proved({ path, proof = "" }: MockRequest, action: () => MockAnswer): MockAnswer {
    const claims = proof.split(".")[1] ?? "";
    const address =
      claims && field(JSON.parse(atob(claims.replaceAll("-", "+").replaceAll("_", "/"))), "htu");
    if (this.#proofs.has(proof) || !String(address).endsWith(path)) {
      const errors = [{ type: "proof", loc: ["header", "DPoP"], msg: "Invalid DPoP proof" }];
      return refuse(422, "validation_failed", "Invalid request", { errors });
    }
    this.#proofs.add(proof);
    return action();
  }

  #open(account: MockAccount): MockAnswer {
    this.#count += 1;
    const token = `access-${this.#count}`;
    this.#opened.set(token, account.username);
    return ok({
      access_token: token,
      access_expires_at: seconds() + 900,
      refresh_token: `refresh-${this.#count} ${account.username}`,
      refresh_expires_at: seconds() + 604_800,
    });
  }
}
