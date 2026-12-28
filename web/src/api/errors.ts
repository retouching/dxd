import { Fields } from "@/api/fields";
import { formatDate, formatSize, formatWait } from "@/upload/format";

/** The code of an answer that does not come from the API: the server is off, or a proxy answered in its place. */
export const NO_ANSWER = "no_answer";

interface ApiErrorOptions {
  code: string;
  message: string;
  data?: Fields | undefined;
  /** In seconds. */
  retryAfter?: number | undefined;
}

/** A refusal of the API. Its message can be shown. */
export class ApiError extends Error {
  readonly code: string;
  readonly data: Fields | undefined;
  readonly retryAfter: number | undefined;

  constructor({ code, message, data, retryAfter }: ApiErrorOptions) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.data = data;
    this.retryAfter = retryAfter;
  }
}

/** Whether an error is the one with this code. */
export function hasCode(error: unknown, code: string): error is ApiError {
  return error instanceof ApiError && error.code === code;
}

const TEMPORARY = [NO_ANSWER, "service_unavailable", "internal_error", "rate_limited"];

/** Whether the same request can work a moment later. */
export function isTemporary(error: unknown): error is ApiError {
  return error instanceof ApiError && TEMPORARY.includes(error.code);
}

export function noAnswer(): ApiError {
  return new ApiError({
    code: NO_ANSWER,
    message: "The server does not answer. Try again in a moment.",
  });
}

const MESSAGES: ReadonlyMap<string, string> = new Map([
  ["album_full", "An album takes 1,000 files at most."],
  ["album_password_wrong", "This password is wrong."],
  ["anonymous_upload_disabled", "Only people with an account can upload files here."],
  ["captcha_refused", "The captcha was refused. Solve the new one."],
  ["file_infected", "The antivirus of this site refused this file."],
  ["file_not_media", "Albums only take images, videos and sounds."],
  ["file_password_wrong", "This password is wrong."],
  ["challenge_invalid", "This step took too long. Start again."],
  ["file_type_blocked", "This site does not accept files of this type."],
  ["internal_error", "The server has a problem. Try again later."],
  ["invalid_code", "This code is wrong or was already used."],
  ["invalid_credentials", "Wrong username or password."],
  ["passkey_refused", "This passkey was refused. Enter your password instead."],
  ["quota_exceeded", "Your account has no room left for this file."],
  ["permission_missing", "Your account cannot do this."],
  ["root_protected", "The root account is managed from the command line of the server."],
  ["service_unavailable", "The server has a problem. Try again later."],
  ["storage_full", "This site has no room left for this file."],
  ["too_many_albums", "Your account has 1,000 albums, the maximum."],
  ["too_many_passkeys", "Your account has 20 passkeys, the maximum."],
  ["two_factor_required", "Admins need two-factor login. Set it up first."],
  ["two_factor_setup_missing", "The setup took too long. Start again."],
  ["unauthenticated", "Your session ended. Log in again."],
  ["username_taken", "Somebody already has this username."],
  ["upload_refused", "The upload stopped. Add the file again."],
]);

/** When a ban or a block ends, if it does. */
function untilDate(data?: Fields): string {
  const until = data?.numberOrNull("until") ?? null;
  return until === null ? "" : ` until ${formatDate(until)}`;
}

/** Tells people what happened, in the words of the site. */
function explain(code: string, detail: string, data?: Fields, retryAfter?: number): string {
  switch (code) {
    case "account_banned":
      return `This account is banned${untilDate(data)}.`;
    case "file_too_large":
      return data?.has("limit")
        ? `This file is larger than ${formatSize(data.number("limit"))}, the maximum here.`
        : "This file is too large.";
    case "rate_limited":
      return retryAfter === undefined
        ? "Too many requests. Try again later."
        : `Too many requests. Try again in ${formatWait(retryAfter)}.`;
    case "upload_blocked":
      return `You cannot upload files here${untilDate(data)}.`;
    default:
      return MESSAGES.get(code) ?? `${detail}.`;
  }
}

/** What the API says about a session that ended, for the pages that find it out by themselves. */
export function sessionEnded(): ApiError {
  const code = "unauthenticated";
  return new ApiError({ code, message: explain(code, "") });
}

/** Whether the server refused a DPoP proof. It does so when the clock of the browser is wrong by more than 5 minutes. */
export function isProofRefusal(error: unknown): boolean {
  return (
    hasCode(error, "validation_failed") &&
    (error.data?.list("errors") ?? []).some((value) => {
      const place = new Fields(value).list("loc");
      return place.includes("header") && place.includes("DPoP");
    })
  );
}

/** Reads the refusal of an answer. */
export function toApiError(answer: unknown, retryAfter: string | null): ApiError {
  const error = new Fields(answer).object("error");
  const code = error.text("code");
  const data = error.has("data") ? error.object("data") : undefined;
  const wait = retryAfter === null ? undefined : Number.parseInt(retryAfter, 10);
  return new ApiError({
    code,
    message: explain(code, error.text("detail"), data, wait),
    data,
    retryAfter: wait,
  });
}
