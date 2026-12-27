// The fields of the API keep their names. docs/api.md describes them.

export interface Limits {
  max_size: number | null;
  min_duration: number;
  max_duration: number | null;
  permanent: boolean;
}

export type PageName = "faq" | "privacy" | "terms";

export interface SiteConfig {
  registration_mode: "disabled" | "invite" | "open";
  anonymous_uploads: boolean;
  limits: { anonymous: Limits; user: Limits };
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
  duration: number;
  removeMetadata: boolean;
}

/** Sends a file. It rejects with an error whose message can be shown, or with an AbortError after a cancellation. */
export type Send = (
  file: File,
  options: UploadOptions,
  progress: (sent: number) => void,
  signal: AbortSignal,
) => Promise<StoredFile>;

export type UploadState =
  | { status: "waiting" }
  | { status: "sending"; sent: number }
  | { status: "done"; stored: StoredFile }
  | { status: "failed"; reason: string };

export interface Upload {
  key: string;
  name: string;
  size: number;
  /** Address of a picture of the file, for the images that the browser can show. */
  preview?: string;
  state: UploadState;
}
