import type { ApiKey } from "@/account/settings";

export interface ShareXOptions {
  /** `null` keeps the files without an end date. */
  duration: number | null;
  removeMetadata: boolean;
}

/**
 * The version of ShareX that the config is written for. ShareX refuses a config without one, and reads the config of 13.7.1 or before
 * with its old syntax. This one comes from the example of its docs.
 */
const VERSION = "17.0.0";

/** The config that docs/api.md describes. ShareX opens a file that ends with .sxcu. */
export function shareXConfig({ key, url }: ApiKey, options: ShareXOptions): string {
  const config = {
    Version: VERSION,
    DestinationType: "ImageUploader, TextUploader, FileUploader",
    RequestMethod: "POST",
    RequestURL: url,
    Parameters: {
      ...(options.duration !== null && { duration: String(options.duration) }),
      ...(options.removeMetadata && { remove_metadata: "true" }),
    },
    Headers: { Authorization: `Bearer ${key}` },
    Body: "MultipartFormData",
    FileFormName: "file",
    URL: "{json:data.url}",
    DeletionURL: "{json:data.deletion_url}",
    ErrorMessage: "{json:error.detail}",
  };
  return `${JSON.stringify(config, null, 2)}\n`;
}
