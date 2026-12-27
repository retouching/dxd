import { field, type MockAnswer, type MockRequest, ok, refuse, seconds } from "./answer";

export interface MockAccount {
  username: string;
  password: string;
  /** Asked after the password, for an account with two-factor authentication. */
  code?: string;
}

/** The logins of docs/api.md. The first account is the one of the passkey. */
export class MockAccounts {
  readonly #accounts: readonly MockAccount[];
  /** The account of each access token. */
  readonly #opened = new Map<string, MockAccount>();
  readonly #proofs = new Set<string>();
  #count = 0;

  constructor(accounts: readonly MockAccount[]) {
    this.#accounts = accounts;
  }

  /** The account of an access token. */
  of(token: string | undefined): MockAccount | undefined {
    return this.#opened.get(token ?? "");
  }

  /** Ends the access tokens, as time does. */
  expire(): void {
    this.#opened.clear();
  }

  logIn(request: MockRequest): MockAnswer {
    const { body } = request;
    const account = this.#named(field(body, "username"));
    if (!account || account.password !== field(body, "password")) {
      return refuse(401, "invalid_credentials", "Wrong username or password");
    }
    return this.#proved(request, () =>
      account.code === undefined
        ? this.#open(account)
        : ok({ challenge_token: account.username, challenge_expires_at: seconds() + 300 }),
    );
  }

  confirm(request: MockRequest): MockAnswer {
    const account = this.#named(field(request.body, "challenge_token"));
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
    const account = this.#named(token.slice(token.indexOf(" ") + 1));
    return account
      ? this.#proved(request, () => this.#open(account))
      : refuse(401, "refresh_refused", "Log in again");
  }

  logOut({ token = "" }: MockRequest): MockAnswer {
    return this.#opened.delete(token)
      ? ok(null)
      : refuse(401, "unauthenticated", "Invalid session");
  }

  #named(username: unknown): MockAccount | undefined {
    return this.#accounts.find((account) => account.username === username);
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
    this.#opened.set(token, account);
    return ok({
      access_token: token,
      access_expires_at: seconds() + 900,
      refresh_token: `refresh-${this.#count} ${account.username}`,
      refresh_expires_at: seconds() + 604_800,
    });
  }
}
