import { ResetLinkError, type ResetPassword } from "@/account/password";
import { REGISTRATION_REFUSALS, type Register, RegistrationError } from "@/account/registration";
import type { AccountSettings } from "@/account/settings";
import type { SessionStore } from "@/account/store";
import type { Account, LogIn } from "@/account/types";
import type { Administration } from "@/admin/types";
import { accountSession } from "@/api/account";
import { administration } from "@/api/admin/administration";
import { readConfig, readStartedUpload, readTextPage } from "@/api/answers";
import { counter, type LoadCounts } from "@/api/counts";
import { hasCode } from "@/api/errors";
import { accountLibrary, publicGallery } from "@/api/library";
import { transfer } from "@/api/parts";
import { request, requestFields } from "@/api/request";
import { accountSettings } from "@/api/settings";
import { uploadAddress } from "@/api/uploadAddress";
import { behindCaptcha, visitorSession, type WithSession } from "@/api/visitor";
import type { SolveCaptcha } from "@/captcha/required";
import type { Gallery, Library } from "@/library/types";
import type { LoadPage } from "@/pages/types";
import { type DeleteByLink, InvalidLinkError } from "@/upload/deletion";
import type { Send, SiteConfig, UploadOptions } from "@/upload/types";

/** What a page needs to know before it shows anything. */
export interface Site {
  config: SiteConfig;
  /** Who is logged in, or nobody. */
  account: Account | null;
}

export interface Api {
  /** What the last page learned about the site, so the next one shows at once. It can be out of date. */
  known: () => Site | undefined;
  /** Whether a page of this visit already had an answer of the server. */
  started: () => boolean;
  /** The settings of the site. It asks for them once, and again after an admin changes them. */
  config: () => Promise<SiteConfig>;
  /** Who is logged in with this browser. */
  account: () => Promise<Account | null>;
  register: Register;
  resetPassword: ResetPassword;
  logIn: LogIn;
  /** Closes the session. The browser forgets it even when the server does not answer. */
  logOut: () => Promise<void>;
  /** Sends a file without an account. */
  send: Send;
  /** Sends a file with the account that is logged in. */
  sendWithAccount: Send;
  solveCaptcha: SolveCaptcha;
  page: LoadPage;
  deleteByLink: DeleteByLink;
  library: Library;
  gallery: Gallery;
  counts: LoadCounts;
  settings: AccountSettings;
  /** Where a program sends files with an API key. */
  uploads: string;
  /** For admins. */
  admin: Administration;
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

function sender(address: string, withSession: WithSession): Send {
  return async (file, options, progress, signal, onScan) => {
    const body = describe(file, options);
    const start = (token: string): ReturnType<typeof requestFields> =>
      requestFields("POST", `${address}/v1/uploads`, { token, body, signal });
    const upload = readStartedUpload(await behindCaptcha(() => withSession(start)));
    const url = `${address}/v1/uploads/${upload.id}`;
    try {
      return await transfer({ url, upload, file, progress, signal, onScan });
    } catch (error) {
      // The server frees the place of the file now instead of tomorrow. Nobody waits for it.
      request("DELETE", url, { token: upload.token, keepalive: true }).catch(() => undefined);
      throw error;
    }
  };
}

/** The API at this address, for one page. The store keeps people logged in. */
export function createApi(address: string, store: SessionStore): Api {
  const withVisitor = visitorSession(address);
  const { withAccount, knownAccount, ...session } = accountSession({ address, store, withVisitor });
  let config: Promise<SiteConfig> | undefined;
  let knownConfig: SiteConfig | undefined;

  return {
    ...session,
    library: accountLibrary(address, withAccount),
    gallery: publicGallery(address),
    counts: counter(address, withAccount),
    settings: accountSettings(address, withAccount),
    uploads: uploadAddress(address),
    admin: administration(address, withAccount, () => {
      config = undefined;
    }),
    send: sender(address, withVisitor),
    sendWithAccount: sender(address, withAccount),

    known: () => {
      const account = knownAccount();
      return knownConfig && account !== undefined ? { config: knownConfig, account } : undefined;
    },

    started: () => knownConfig !== undefined,

    config: async () => {
      config ??= requestFields("GET", `${address}/v1/config`).then(readConfig);
      try {
        knownConfig = await config;
        return knownConfig;
      } catch (error) {
        config = undefined;
        throw error;
      }
    },

    register: async ({ username, password, invite }) => {
      const body = { username, password, ...(invite && { invite }) };
      try {
        await behindCaptcha(() =>
          withVisitor((token) => request("POST", `${address}/v1/auth/register`, { token, body })),
        );
      } catch (error) {
        const reason = REGISTRATION_REFUSALS.find((code) => hasCode(error, code));
        throw reason ? new RegistrationError(reason) : error;
      }
    },

    resetPassword: async (code, password) => {
      const url = `${address}/v1/auth/password-reset`;
      const body = { code, password };
      try {
        await behindCaptcha(() => withVisitor((token) => request("POST", url, { token, body })));
      } catch (error) {
        throw hasCode(error, "link_invalid") ? new ResetLinkError() : error;
      }
    },

    page: async (name, signal) => {
      try {
        return readTextPage(await requestFields("GET", `${address}/v1/pages/${name}`, { signal }));
      } catch (error) {
        throw hasCode(error, "not_found") ? new Error("This page is not online any more.") : error;
      }
    },

    solveCaptcha: async (captcha) => {
      await withVisitor((token) =>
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
