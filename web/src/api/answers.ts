import type { Account } from "@/account/types";
import type { Fields } from "@/api/fields";
import { PAGE_NAMES, type TextPage } from "@/pages/types";
import type { Limits, SiteConfig, StoredFile } from "@/upload/types";

function readLimits(limits: Fields): Limits {
  return {
    max_size: limits.numberOrNull("max_size"),
    min_duration: limits.number("min_duration"),
    max_duration: limits.numberOrNull("max_duration"),
    permanent: limits.flag("permanent"),
  };
}

export function readConfig(config: Fields): SiteConfig {
  const captcha = config.objectOrNull("captcha");
  const limits = config.object("limits");
  const upload = config.object("upload");
  const pages = config.list("pages");
  return {
    captcha: captcha && {
      provider: captcha.choice("provider", ["turnstile", "hcaptcha"]),
      site_key: captcha.text("site_key"),
      uploads: captcha.number("uploads"),
    },
    registration_mode: config.choice("registration_mode", ["disabled", "invite", "open"]),
    anonymous_uploads: config.flag("anonymous_uploads"),
    limits: {
      anonymous: readLimits(limits.object("anonymous")),
      user: readLimits(limits.object("user")),
    },
    upload: {
      part_size: upload.number("part_size"),
      parallel_parts: upload.number("parallel_parts"),
    },
    pages: PAGE_NAMES.filter((page) => pages.includes(page)),
  };
}

export function readTextPage(page: Fields): TextPage {
  return {
    name: page.choice("name", PAGE_NAMES),
    content: page.text("content"),
    updated_at: page.number("updated_at"),
  };
}

export function readAccount(account: Fields): Account {
  const storage = account.object("storage");
  const key = account.objectOrNull("api_key");
  return {
    username: account.text("username"),
    role: account.choice("role", ["user", "admin", "root"]),
    two_factor: account.flag("two_factor"),
    storage: { used: storage.number("used"), limit: storage.numberOrNull("limit") },
    limits: readLimits(account.object("limits")),
    api_key: key && { created_at: key.number("created_at") },
  };
}

export function readFile(file: Fields): StoredFile {
  return {
    id: file.text("id"),
    url: file.text("url"),
    size: file.number("size"),
    visibility: file.choice("visibility", ["public", "private"]),
    expires_at: file.numberOrNull("expires_at"),
    ...(file.has("deletion_url") && { deletion_url: file.text("deletion_url") }),
  };
}

/** An upload that the server waits for. */
export interface StartedUpload {
  id: string;
  token: string;
  partSize: number;
  partCount: number;
  parallelParts: number;
}

export function readStartedUpload(upload: Fields): StartedUpload {
  return {
    id: upload.text("id"),
    token: upload.text("upload_token"),
    partSize: upload.number("part_size"),
    partCount: upload.number("part_count"),
    parallelParts: upload.number("parallel_parts"),
  };
}

/** The numbers of the parts that the server did not receive. */
export function readMissing(data: Fields): number[] {
  return data.list("missing").filter((part) => typeof part === "number");
}
