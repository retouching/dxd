import { createPasskey } from "@/account/passkey";
import type { AccountSettings, ApiKey, Passkey } from "@/account/settings";
import { accountCalls } from "@/api/accountCalls";
import { hasCode } from "@/api/errors";
import type { Fields } from "@/api/fields";
import { uploadAddress } from "@/api/uploadAddress";
import type { WithSession } from "@/api/visitor";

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
  const { ask, change, all } = accountCalls(withAccount);
  const askForKey = async (method: "GET" | "POST"): Promise<ApiKey> => ({
    key: (await ask(method, `${me}/api-key`)).text("api_key"),
    url: uploadAddress(address),
  });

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
      const setup = await ask("POST", `${me}/two-factor/setup`);
      return { secret: setup.text("secret"), url: setup.text("url") };
    },
    confirmTwoFactor: async (code) =>
      readCodes(await ask("POST", `${me}/two-factor/confirm`, { code })),
    renewRecoveryCodes: async () => readCodes(await ask("POST", `${me}/two-factor/recovery-codes`)),
    turnOffTwoFactor: () => change("DELETE", `${me}/two-factor`),

    passkeys: (signal) => all(`${me}/passkeys`, readPasskey, signal),
    addPasskey: async (name) => {
      const start = await ask("POST", `${me}/passkeys/options`);
      const credential = await createPasskey(start.object("options").object("publicKey"));
      const body = { challenge_token: start.text("challenge_token"), name, credential };
      await change("POST", `${me}/passkeys`, body);
    },
    renamePasskey: (id, name) => change("PATCH", `${me}/passkeys/${id}`, { name }),
    removePasskey: (id) => change("DELETE", `${me}/passkeys/${id}`),

    readKey: () => askForKey("GET"),
    ensureKey: async () => {
      try {
        return await askForKey("GET");
      } catch (error) {
        if (hasCode(error, "not_found")) {
          return askForKey("POST");
        }
        throw error;
      }
    },
    replaceKey: () => askForKey("POST"),
    revokeKey: () => change("DELETE", `${me}/api-key`),

    deleteFiles: () => change("DELETE", `${me}/files`),
    deleteAccount: () => change("DELETE", me),
  };
}
