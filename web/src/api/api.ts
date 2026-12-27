import { readConfig, readStartedUpload } from "@/api/answers";
import { hasCode } from "@/api/errors";
import { transfer } from "@/api/parts";
import { request, requestFields } from "@/api/request";
import { CaptchaRequiredError, type SolveCaptcha } from "@/captcha/required";
import { type DeleteByLink, InvalidLinkError } from "@/upload/deletion";
import type { Send, SiteConfig, UploadOptions } from "@/upload/types";

export interface Api {
  /** The settings of the site. It asks for them once. */
  config: () => Promise<SiteConfig>;
  send: Send;
  solveCaptcha: SolveCaptcha;
  deleteByLink: DeleteByLink;
}

/** Runs an action with the token of an anonymous session, which it opens when there is none. */
type WithSession = <T>(action: (token: string) => Promise<T>) => Promise<T>;

function anonymousSession(address: string): WithSession {
  let opened: Promise<string> | undefined;

  async function open(): Promise<string> {
    const session = await requestFields("POST", `${address}/v1/auth/anonymous`);
    return session.text("access_token");
  }

  async function token(): Promise<string> {
    opened ??= open();
    try {
      return await opened;
    } catch (error) {
      opened = undefined;
      throw error;
    }
  }

  return async (action) => {
    try {
      return await action(await token());
    } catch (error) {
      if (!hasCode(error, "unauthenticated")) {
        throw error;
      }
    }
    opened = undefined; // it lasts 5 minutes
    return await action(await token());
  };
}

function describe(file: File, options: UploadOptions): Record<string, unknown> {
  return {
    name: file.name,
    size: file.size,
    visibility: options.visibility,
    duration: options.duration,
    remove_metadata: options.removeMetadata,
    ...(options.visibility === "private" && { password: options.password }),
  };
}

/** The API at this address, for people without an account. It keeps the session in memory only. */
export function createApi(address: string): Api {
  const withSession = anonymousSession(address);
  let config: Promise<SiteConfig> | undefined;

  return {
    config: async () => {
      config ??= requestFields("GET", `${address}/v1/config`).then(readConfig);
      try {
        return await config;
      } catch (error) {
        config = undefined;
        throw error;
      }
    },

    send: async (file, options, progress, signal) => {
      const body = describe(file, options);
      const start = (token: string): ReturnType<typeof requestFields> =>
        requestFields("POST", `${address}/v1/uploads`, { token, body, signal });
      let upload: ReturnType<typeof readStartedUpload>;
      try {
        upload = readStartedUpload(await withSession(start));
      } catch (error) {
        throw hasCode(error, "captcha_required") ? new CaptchaRequiredError() : error;
      }
      const url = `${address}/v1/uploads/${upload.id}`;
      try {
        return await transfer({ url, upload, file, progress, signal });
      } catch (error) {
        // The server frees the place of the file now instead of tomorrow. Nobody waits for it.
        request("DELETE", url, { token: upload.token, keepalive: true }).catch(() => undefined);
        throw error;
      }
    },

    solveCaptcha: async (captcha) => {
      await withSession((token) =>
        request("POST", `${address}/v1/auth/captcha`, { token, body: { captcha } }),
      );
    },

    deleteByLink: async (code) => {
      try {
        await request("POST", `${address}/v1/deletions`, { body: { code } });
      } catch (error) {
        throw hasCode(error, "link_invalid") ? new InvalidLinkError() : error;
      }
    },
  };
}
