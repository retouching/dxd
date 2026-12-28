import type { PageName } from "@/pages/types";

// The fields of the API keep their names. docs/api.md describes them.

export interface Limits {
  max_size: number | null;
  min_duration: number;
  max_duration: number | null;
  permanent: boolean;
}

export interface CaptchaConfig {
  provider: "turnstile" | "hcaptcha";
  site_key: string;
  /** Anonymous uploads that one captcha allows. */
  uploads: number;
}

export interface SiteConfig {
  captcha: CaptchaConfig | null;
  registration_mode: "disabled" | "invite" | "open";
  anonymous_uploads: boolean;
  limits: { anonymous: Limits; user: Limits };
  /** The size of the parts of a large file, in bytes, and how many go at the same time. */
  upload: { part_size: number; parallel_parts: number };
  pages: readonly PageName[];
}

export type Visibility = "public" | "private";

export interface StoredFile {
  id: string;
  url: string;
  size: number;
  visibility: Visibility;
  expires_at: number | null;
  deletion_url?: string;
}

export interface UploadOptions {
  visibility: Visibility;
  password: string;
  /** In seconds. `null` keeps the file without an end date. */
  duration: number | null;
  removeMetadata: boolean;
}

/**
 * Sends a file. It rejects with an error whose message can be shown, with a CaptchaRequiredError before anything is sent,
 * or with an AbortError after a cancellation. `onScan` tells that the antivirus of the site needs time to read the file.
 */
export type Send = (
  file: File,
  options: UploadOptions,
  progress: (sent: number) => void,
  signal: AbortSignal,
  onScan?: () => void,
) => Promise<StoredFile>;

export type UploadState =
  | { status: "waiting" }
  | { status: "sending"; sent: number }
  | { status: "scanning" }
  | { status: "done"; stored: StoredFile }
  | { status: "failed"; reason: string };

export interface Upload {
  key: string;
  name: string;
  size: number;
  state: UploadState;
}
