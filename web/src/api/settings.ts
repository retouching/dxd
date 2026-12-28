import { createPasskey } from "@/account/passkey";
import { type AccountSettings, type Passkey, SudoRequiredError } from "@/account/settings";
import { hasCode } from "@/api/errors";
import { Fields } from "@/api/fields";
import { request, requestAnswer, requestFields } from "@/api/request";
import type { WithSession } from "@/api/visitor";

/** Runs an action that can need a confirmation first. */
export async function behindSudo<T>(action: () => Promise<T>): Promise<T> {
  try {
    return await action();
  } catch (error) {
    throw hasCode(error, "sudo_required") ? new SudoRequiredError() : error;
  }
}

function readPasskey(passkey: Fields): Passkey {
  return {
    id: passkey.text("id"),
    name: passkey.text("name"),
    created_at: passkey.number("created_at"),
    last_used_at: passkey.numberOrNull("last_used_at"),
  };
}

function readCodes(answer: Fields): readonly string[] {
  return answer.list("recovery_codes").filter((code) => typeof code === "string");
}

export function accountSettings(address: string, withAccount: WithSession): AccountSettings {
  const me = `${address}/v1/me`;
  type Body = Readonly<Record<string, unknown>>;

  const ask = (url: string, body?: Body): Promise<Fields> =>
    behindSudo(() =>
      withAccount((token) => requestFields("POST", url, { token, ...(body && { body }) })),
    );
  async function change(
    method: "POST" | "PATCH" | "DELETE",
    url: string,
    body?: Body,
  ): Promise<void> {
    await behindSudo(() =>
      withAccount((token) => request(method, url, { token, ...(body && { body }) })),
    );
  }

  return {
    confirm: async (secret) => {
      try {
        await change("POST", `${address}/v1/auth/sudo`, secret);
      } catch (error) {
        // the API talks about a username, which nobody enters here
        throw hasCode(error, "invalid_credentials") ? new Error("This password is wrong.") : error;
      }
    },
    changePassword: (password) => change("POST", `${me}/password`, { password }),

    setUpTwoFactor: async () => {
      const setup = await ask(`${me}/two-factor/setup`);
      return { secret: setup.text("secret"), url: setup.text("url") };
    },
    confirmTwoFactor: async (code) => readCodes(await ask(`${me}/two-factor/confirm`, { code })),
    renewRecoveryCodes: async () => readCodes(await ask(`${me}/two-factor/recovery-codes`)),
    turnOffTwoFactor: () => change("DELETE", `${me}/two-factor`),

    passkeys: async (signal) => {
      const answer = await withAccount((token) =>
        requestAnswer("GET", `${me}/passkeys`, { token, signal }),
      );
      return answer.list("data").map((passkey) => readPasskey(new Fields(passkey)));
    },
    addPasskey: async (name) => {
      const start = await ask(`${me}/passkeys/options`);
      const credential = await createPasskey(start.object("options").object("publicKey"));
      const body = { challenge_token: start.text("challenge_token"), name, credential };
      await change("POST", `${me}/passkeys`, body);
    },
    renamePasskey: (id, name) => change("PATCH", `${me}/passkeys/${id}`, { name }),
    removePasskey: (id) => change("DELETE", `${me}/passkeys/${id}`),

    createKey: async () => ({
      key: (await ask(`${me}/api-key`)).text("api_key"),
      url: new URL(`${address}/v1/uploads`, window.location.href).href,
    }),
    revokeKey: () => change("DELETE", `${me}/api-key`),

    deleteFiles: () => change("DELETE", `${me}/files`),
    deleteAccount: () => change("DELETE", me),
  };
}
