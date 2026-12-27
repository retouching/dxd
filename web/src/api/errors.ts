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
  ["anonymous_upload_disabled", "Only people with an account can upload files here."],
  ["captcha_refused", "The captcha was refused. Solve the new one."],
  ["file_type_blocked", "This site does not accept files of this type."],
  ["internal_error", "The server has a problem. Try again later."],
  ["service_unavailable", "The server has a problem. Try again later."],
  ["storage_full", "This site has no room left for this file."],
  ["upload_refused", "The upload stopped. Add the file again."],
]);

/** Tells people what happened, in the words of the site. */
function explain(code: string, detail: string, data?: Fields, retryAfter?: number): string {
  switch (code) {
    case "file_too_large":
      return data?.has("limit")
        ? `This file is larger than ${formatSize(data.number("limit"))}, the maximum here.`
        : "This file is too large.";
    case "rate_limited":
      return retryAfter === undefined
        ? "Too many requests. Try again later."
        : `Too many requests. Try again in ${formatWait(retryAfter)}.`;
    case "upload_blocked": {
      const until = data?.numberOrNull("until") ?? null;
      return until === null
        ? "Uploads are blocked for this address."
        : `Uploads are blocked for this address until ${formatDate(until)}.`;
    }
    default:
      return MESSAGES.get(code) ?? `${detail}.`;
  }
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
