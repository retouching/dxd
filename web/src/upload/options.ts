import type { Limits, UploadOptions } from "@/upload/types";

export const PASSWORD_LENGTH = 8;

const WEEK = 604_800;

export function defaultOptions(limits: Limits): UploadOptions {
  return {
    visibility: "public",
    password: "",
    duration: limits.max_duration ?? WEEK,
    removeMetadata: false,
  };
}

/** Whether these options need a longer password before a file can be sent. */
export function needsPassword({ visibility, password }: UploadOptions): boolean {
  return visibility === "private" && password.length < PASSWORD_LENGTH;
}
