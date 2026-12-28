import { describe, expect, it, vi } from "vitest";
import { createProofKey, prove } from "@/account/proof";
import type { SessionStore } from "@/account/store";
import type { Api } from "@/api/api";
import { refuse } from "../mock/answer";
import type { MockApi } from "../mock/api";
import { ADDRESS, connect, memoryStore } from "./support/site";

const ACCOUNTS = [{ username: "issei", password: "long enough" }];

async function logIn(
  store: SessionStore = memoryStore(),
): Promise<{ api: Api; mock: MockApi; store: SessionStore }> {
  const { api, mock } = connect({ accounts: ACCOUNTS }, store);
  await api.logIn.withPassword("issei", "long enough");
  return { api, mock, store };
}

function decode(part = ""): Uint8Array<ArrayBuffer> {
  return Uint8Array.from(atob(part.replaceAll("-", "+").replaceAll("_", "/")), (letter) =>
    letter.charCodeAt(0),
  );
}

function read(part?: string): unknown {
  return JSON.parse(new TextDecoder().decode(decode(part)));
}

function count(mock: MockApi, path: string): number {
  return mock.requests.filter((request) => request.path === path).length;
}

describe("a DPoP proof", () => {
  it("has the public key, the address and a signature that this key verifies", async () => {
    const key = await createProofKey();
    const proof = await prove(key, `${ADDRESS}/v1/auth/login`);
    const [header, claims, signature] = proof.split(".");
    expect(read(header)).toEqual({
      typ: "dpop+jwt",
      alg: "ES256",
      jwk: { kty: "EC", crv: "P-256", x: expect.any(String), y: expect.any(String) },
    });
    expect(read(claims)).toEqual({
      jti: expect.any(String),
      htm: "POST",
      htu: "https://api.example.com/v1/auth/login",
      iat: expect.closeTo(Date.now() / 1000, -1),
    });
    const content = new TextEncoder().encode(`${header}.${claims}`);
    const algorithm = { name: "ECDSA", hash: "SHA-256" };
    expect(await crypto.subtle.verify(algorithm, key.publicKey, decode(signature), content)).toBe(
      true,
    );
  });

  it("has a private key that cannot be read", async () => {
    const { privateKey } = await createProofKey();
    await expect(crypto.subtle.exportKey("jwk", privateKey)).rejects.toThrow();
  });
});

describe("what the last page learned", () => {
  it("is forgotten after a login and after a logout", async () => {
    const { api } = connect({ accounts: ACCOUNTS });
    expect(api.known()).toBeUndefined();
    await Promise.all([api.config(), api.account()]);
    expect(api.known()).toMatchObject({ account: null });
    await api.logIn.withPassword("issei", "long enough");
    expect(api.known()).toBeUndefined();
    await api.account();
    expect(api.known()).toMatchObject({ account: { username: "issei" } });
    await api.logOut();
    expect(api.known()).toBeUndefined();
  });

  it("does not come from an answer about the session before", async () => {
    const { api } = await logIn();
    await api.config();
    const late = api.account();
    await api.logOut();
    await late;
    expect(api.known()).toBeUndefined();
  });

  it("is forgotten when the session is over", async () => {
    const { api, mock, store } = await logIn();
    await Promise.all([api.config(), api.account()]);
    mock.expireSessions();
    mock.failNext(/refresh/, refuse(401, "refresh_refused", "Log in again"));
    expect(api.known()).toBeDefined();
    await expect(api.library.createAlbum({ name: "club", password: null })).rejects.toThrow(
      "Your session ended. Log in again.",
    );
    expect(await store.read()).toBeNull();
    expect(api.known()).toBeUndefined();
  });
});

describe("the session of an account", () => {
  it("opens again in another page of the browser", async () => {
    const { store } = await logIn();
    const { api, mock } = connect({ accounts: ACCOUNTS }, store);
    expect(await api.account()).toMatchObject({ username: "issei" });
    expect(mock.requests.map(({ path }) => path)).toEqual(["/v1/auth/refresh", "/v1/me"]);
  });

  it("is renewed once when several requests need it, and keeps the new refresh token", async () => {
    const { api, mock, store } = await logIn();
    const before = await store.read();
    mock.expireSessions();
    const answers = await Promise.all([api.account(), api.account()]);
    expect(answers).toEqual([
      expect.objectContaining({ username: "issei" }),
      expect.objectContaining({ username: "issei" }),
    ]);
    expect(count(mock, "/v1/auth/refresh")).toBe(1);
    const after = await store.read();
    expect(after?.refreshToken).not.toBe(before?.refreshToken);
    expect(after?.proofKey).toBe(before?.proofKey);
  });

  it("ends when the server refuses to renew it", async () => {
    const { api, mock, store } = await logIn();
    mock.expireSessions();
    mock.failNext(/refresh/, refuse(401, "refresh_refused", "Log in again"));
    expect(await api.account()).toBeNull();
    expect(await store.read()).toBeNull();
  });

  it.each(["accepts", "refuses"])(
    "stays when the server %s late to renew the one before it",
    async (verdict) => {
      const { api, mock, store } = await logIn();
      const send = fetch;
      const { promise, resolve: answer } = Promise.withResolvers<void>();
      vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
        if (url.endsWith("/refresh")) {
          await promise;
        }
        return send(url, init);
      });
      mock.expireSessions();
      if (verdict === "refuses") {
        mock.failNext(/refresh/, refuse(401, "refresh_refused", "Log in again"));
      }
      const late = api.account();
      await vi.waitFor(() => expect(count(mock, "/v1/me")).toBe(1));
      await api.logIn.withPassword("issei", "long enough");
      const session = await store.read();
      answer();
      expect(await late).toBeNull();
      expect(await store.read()).toBe(session);
      expect(await api.account()).toMatchObject({ username: "issei" });
    },
  );

  it("is renewed by the first request that the server refuses", async () => {
    const { api, mock } = await logIn();
    mock.expireSessions();
    expect(await api.library.createAlbum({ name: "club", password: null })).toMatchObject({
      name: "club",
    });
    expect(count(mock, "/v1/auth/refresh")).toBe(1);
  });

  it("stays when the server does not answer", async () => {
    const { api, mock, store } = await logIn();
    mock.expireSessions();
    mock.failNext(/refresh/);
    await expect(api.account()).rejects.toThrow("The server does not answer.");
    expect(await store.read()).not.toBeNull();
    expect(await api.account()).toMatchObject({ username: "issei" });
  });

  it("does not send a file without the account when the session has ended", async () => {
    const { api, mock, store } = await logIn();
    mock.expireSessions();
    await store.clear();
    const options = {
      visibility: "public",
      password: "",
      duration: 86400,
      removeMetadata: false,
    } as const;
    const { signal } = new AbortController();
    await expect(
      api.sendWithAccount(new File(["a"], "a.txt"), options, vi.fn(), signal),
    ).rejects.toThrow("Your session ended. Log in again.");
    expect(count(mock, "/v1/auth/anonymous")).toBe(1); // the one of the login
  });

  it("is forgotten after a logout that the server did not receive", async () => {
    const { api, mock, store } = await logIn();
    mock.failNext(/logout/);
    await api.logOut();
    expect(await store.read()).toBeNull();
    expect(await api.account()).toBeNull();
  });
});

describe("a login that fails", () => {
  it("tells to check the clock when the server refuses the proof", async () => {
    const { api, mock } = connect({ accounts: ACCOUNTS });
    const errors = [{ type: "proof", loc: ["header", "DPoP"], msg: "Invalid DPoP proof" }];
    mock.failNext(/login/, refuse(422, "validation_failed", "Invalid request", { errors }));
    await expect(api.logIn.withPassword("issei", "long enough")).rejects.toThrow(
      "The login was refused. Check the date and the time of this device.",
    );
  });

  it("says when the browser stores nothing", async () => {
    const refusal = (): Promise<never> => Promise.reject(new Error("no storage"));
    const { api } = connect(
      { accounts: ACCOUNTS },
      { ...memoryStore(), write: refusal, read: refusal },
    );
    await expect(api.logIn.withPassword("issei", "long enough")).rejects.toThrow(
      "This browser cannot keep the session.",
    );
    expect(await api.account()).toBeNull();
  });

  it("explains a ban", async () => {
    const { api, mock } = connect({ accounts: ACCOUNTS });
    const until = Date.UTC(2027, 0, 3, 12) / 1000;
    mock.failNext(/login/, refuse(403, "account_banned", "This account is banned", { until }));
    await expect(api.logIn.withPassword("issei", "long enough")).rejects.toThrow(
      "This account is banned until January 3, 2027.",
    );
  });
});
