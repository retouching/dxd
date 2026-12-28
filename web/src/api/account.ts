import { askPasskey } from "@/account/passkey";
import { createProofKey, prove } from "@/account/proof";
import type { SavedSession, SessionStore } from "@/account/store";
import { type Account, type LogIn, LogInExpiredError } from "@/account/types";
import { readAccount } from "@/api/answers";
import { hasCode, isProofRefusal, sessionEnded } from "@/api/errors";
import type { Fields } from "@/api/fields";
import { request, requestFields } from "@/api/request";
import { behindCaptcha, type WithSession } from "@/api/visitor";

interface AccountSession {
  logIn: LogIn;
  logOut: () => Promise<void>;
  /** Who is logged in with this browser, after a request to the server. */
  account: () => Promise<Account | null>;
  /** The last answer of `account`, unless the session changed since. */
  knownAccount: () => Account | null | undefined;
  /** Runs an action with the session of the account, and renews it when it needs to. */
  withAccount: WithSession;
}

interface AccountOptions {
  address: string;
  store: SessionStore;
  /** A login starts with an anonymous session. */
  withVisitor: WithSession;
}

/** The session of an account. The browser keeps what renews it, and this page keeps its token in memory. */
export function accountSession({ address, store, withVisitor }: AccountOptions): AccountSession {
  let access: string | undefined;
  let renewal: Promise<string> | undefined;
  let known: Account | null | undefined;
  let changes = 0; // of the session

  /** The key of the login that runs. Its two steps need the same one. */
  let loginKey: CryptoKeyPair | undefined;

  /** An answer that comes after a login, a logout or the end of the session is about the session before it. */
  function forget(): void {
    known = undefined;
    changes += 1;
  }

  /** Sends a request that the key of the browser signs. */
  async function sendSigned(
    path: string,
    key: CryptoKeyPair,
    body: Readonly<Record<string, unknown>>,
    token?: string,
  ): Promise<Fields> {
    const url = `${address}${path}`;
    const proof = await prove(key, url);
    try {
      return await requestFields("POST", url, {
        body,
        proof,
        ...(token !== undefined && { token }),
      });
    } catch (error) {
      throw isProofRefusal(error)
        ? new Error("The login was refused. Check the date and the time of this device.")
        : error;
    }
  }

  async function open(session: Fields, proofKey: CryptoKeyPair): Promise<string> {
    const token = session.text("access_token");
    await store.write({ proofKey, refreshToken: session.text("refresh_token") });
    access = token;
    return token;
  }

  async function openFirst(session: Fields, proofKey: CryptoKeyPair): Promise<void> {
    forget();
    try {
      await open(session, proofKey);
    } catch {
      throw new Error("This browser cannot keep the session. Let this site store data, and retry.");
    }
  }

  async function saved(): Promise<SavedSession | null> {
    try {
      return await store.read();
    } catch {
      return null; // the browser refuses to store anything, or lost the keys
    }
  }

  async function renew(): Promise<string> {
    const before = changes;
    const session = await saved();
    if (!session) {
      forget(); // another page of the browser logged out
      throw sessionEnded();
    }
    const { proofKey, refreshToken } = session;
    let renewed: Fields | undefined;
    try {
      renewed = await sendSigned("/v1/auth/refresh", proofKey, { refresh_token: refreshToken });
    } catch (error) {
      if (!hasCode(error, "refresh_refused")) {
        throw error;
      }
    }
    if (changes !== before) {
      throw sessionEnded(); // a login came first, and the browser keeps its session
    }
    if (renewed) {
      return await open(renewed, proofKey);
    }
    forget();
    await store.clear();
    throw sessionEnded();
  }

  /** Several requests can find out together that the token is too old. */
  async function renewOnce(): Promise<string> {
    renewal ??= renew();
    try {
      return await renewal;
    } finally {
      renewal = undefined;
    }
  }

  const withAccount: WithSession = async (action) => {
    const token = access;
    if (token !== undefined) {
      try {
        return await action(token);
      } catch (error) {
        if (!hasCode(error, "unauthenticated")) {
          throw error;
        }
      }
      if (access === token) {
        access = undefined; // it lasts 15 minutes
      }
    }
    return await action(access ?? (await renewOnce()));
  };

  async function ask(): Promise<Account | null> {
    if (!(await saved())) {
      return null;
    }
    try {
      const load = (token: string): Promise<Fields> =>
        requestFields("GET", `${address}/v1/me`, { token });
      return readAccount(await withAccount(load));
    } catch (error) {
      if (hasCode(error, "unauthenticated")) {
        return null;
      }
      throw error;
    }
  }

  return {
    withAccount,

    account: async () => {
      const before = changes;
      const answer = await ask();
      if (changes === before) {
        known = answer;
      }
      return answer;
    },

    knownAccount: () => known,

    logOut: async () => {
      const close = (token: string): Promise<unknown> =>
        request("POST", `${address}/v1/auth/logout`, { token });
      // Without the server, the session ends by itself: nothing can renew it any more.
      await withAccount(close).catch(() => undefined);
      access = undefined;
      forget();
      await store.clear();
    },

    logIn: {
      withPassword: async (username, password) => {
        const key = await createProofKey();
        const body = { username, password };
        const answer = await behindCaptcha(() =>
          withVisitor((token) => sendSigned("/v1/auth/login", key, body, token)),
        );
        if (answer.has("challenge_token")) {
          loginKey = key;
          return { name: "code", challenge: answer.text("challenge_token") };
        }
        await openFirst(answer, key);
        return { name: "done" };
      },

      withCode: async (challenge, code) => {
        if (!loginKey) {
          throw new LogInExpiredError();
        }
        const body = { challenge_token: challenge, code };
        try {
          await openFirst(await sendSigned("/v1/auth/login/two-factor", loginKey, body), loginKey);
        } catch (error) {
          throw hasCode(error, "challenge_invalid") ? new LogInExpiredError() : error;
        }
        loginKey = undefined;
      },

      withPasskey: async () => {
        const options = await behindCaptcha(() =>
          withVisitor((token) =>
            requestFields("POST", `${address}/v1/auth/passkey/options`, { token }),
          ),
        );
        const credential = await askPasskey(options.object("options").object("publicKey"));
        const key = await createProofKey();
        const body = { challenge_token: options.text("challenge_token"), credential };
        await openFirst(await sendSigned("/v1/auth/passkey", key, body), key);
      },
    },
  };
}
