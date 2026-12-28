import { durations, formatDuration } from "@/upload/format";
import type { Limits, UploadOptions } from "@/upload/types";

export const PASSWORD_LENGTH = 8;

const WEEK = 604_800;

export function defaultOptions(limits: Limits): UploadOptions {
  const offered = durations(limits.min_duration, limits.max_duration);
  return {
    visibility: "public",
    password: "",
    duration: offered.findLast((duration) => duration <= WEEK) ?? offered[0] ?? WEEK,
    removeMetadata: false,
  };
}

/** Whether these options need a longer password before a file can be sent. */
export function needsPassword({ visibility, password }: UploadOptions): boolean {
  return visibility === "private" && password.length < PASSWORD_LENGTH;
}

/** What the options do, in a few words. */
export function describeOptions({ visibility, duration, removeMetadata }: UploadOptions): string {
  const access = visibility === "public" ? "Public" : "Private";
  const end = duration === null ? "permanent" : formatDuration(duration);
  const password = visibility === "public" ? "no password" : "with a password";
  const metadata = removeMetadata ? ", no metadata" : "";
  return `${access}, ${end}, ${password}${metadata}`;
}
