import { hasCode } from "@/api/errors";
import { requestFields } from "@/api/request";
import { CaptchaRequiredError } from "@/captcha/required";

/** Runs an action with the token of a session. */
export type WithSession = <T>(action: (token: string) => Promise<T>) => Promise<T>;

/** Opens an anonymous session when an action needs one, and keeps it in memory. */
export function visitorSession(address: string): WithSession {
  let opened: Promise<string> | undefined;

  async function open(): Promise<string> {
    const session = await requestFields("POST", `${address}/v1/auth/anonymous`);
    return session.text("access_token");
  }

  function current(): Promise<string> {
    if (!opened) {
      const opening = open();
      opened = opening;
      opening.catch(() => {
        if (opened === opening) {
          opened = undefined;
        }
      });
    }
    return opened;
  }

  return async (action) => {
    const used = current();
    try {
      return await action(await used);
    } catch (error) {
      if (!hasCode(error, "unauthenticated")) {
        throw error;
      }
    }
    // It lasts 5 minutes. Another request can have opened the next one.
    if (opened === used) {
      opened = undefined;
    }
    return await action(await current());
  };
}

/** Runs an action that can need a captcha first. */
export async function behindCaptcha<T>(action: () => Promise<T>): Promise<T> {
  try {
    return await action();
  } catch (error) {
    throw hasCode(error, "captcha_required") ? new CaptchaRequiredError() : error;
  }
}
