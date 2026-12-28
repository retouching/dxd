import type {
  FileTotal,
  SiteControls,
  SitePage,
  SiteSettings,
  SiteStats,
  SiteStorage,
} from "@/admin/site";
import type { AccountCalls } from "@/api/accountCalls";
import { readTextPage } from "@/api/answers";
import { Fields, UnknownAnswerError } from "@/api/fields";

function readStorage(storage: Fields): SiteStorage {
  return {
    name: storage.text("name"),
    enabled: storage.flag("enabled"),
    used: storage.number("used"),
    disk_free: storage.numberOrNull("disk_free"),
    disk_total: storage.numberOrNull("disk_total"),
  };
}

function readSitePage(page: Fields): SitePage {
  return { ...readTextPage(page), enabled: page.flag("enabled") };
}

function readWord(value: unknown): string {
  if (typeof value !== "string") {
    throw new UnknownAnswerError();
  }
  return value;
}

function readSettings(settings: Fields): SiteSettings {
  return {
    registration_mode: settings.choice("registration_mode", ["disabled", "invite", "open"]),
    anonymous_uploads: settings.flag("anonymous_uploads"),
    user_permanent_files: settings.flag("user_permanent_files"),
    anonymous_max_duration: settings.number("anonymous_max_duration"),
    user_max_duration: settings.number("user_max_duration"),
    admin_max_duration: settings.number("admin_max_duration"),
    anonymous_max_size: settings.numberOrNull("anonymous_max_size"),
    user_max_size: settings.numberOrNull("user_max_size"),
    admin_max_size: settings.numberOrNull("admin_max_size"),
    total_storage: settings.numberOrNull("total_storage"),
    user_storage: settings.numberOrNull("user_storage"),
    anonymous_storage: settings.numberOrNull("anonymous_storage"),
    anonymous_upload_limit: settings.number("anonymous_upload_limit"),
    blocked_types: settings.list("blocked_types").map(readWord),
  };
}

function readTotal(total: Fields): FileTotal {
  return { count: total.number("count"), size: total.number("size") };
}

function readStats(stats: Fields): SiteStats {
  const storage = stats.object("storage");
  const files = stats.object("files");
  const categories = files.object("categories");
  const accounts = stats.object("accounts");
  return {
    version: stats.text("version"),
    storage: {
      used: storage.number("used"),
      capacity: storage.number("capacity"),
      anonymous_used: storage.number("anonymous_used"),
      storages: storage.list("storages").map((value) => readStorage(new Fields(value))),
    },
    files: {
      total: readTotal(files.object("total")),
      private: readTotal(files.object("private")),
      permanent: readTotal(files.object("permanent")),
      categories: {
        image: readTotal(categories.object("image")),
        video: readTotal(categories.object("video")),
        audio: readTotal(categories.object("audio")),
        document: readTotal(categories.object("document")),
        other: readTotal(categories.object("other")),
      },
    },
    accounts: {
      total: accounts.number("total"),
      blocked: accounts.number("blocked"),
      banned: accounts.number("banned"),
      top: accounts.list("top").map((value) => {
        const account = new Fields(value);
        return {
          id: account.text("id"),
          username: account.text("username"),
          storage_used: account.number("storage_used"),
        };
      }),
    },
    daily: stats.list("daily").map((value) => {
      const day = new Fields(value);
      return { ...readTotal(day), day: day.number("day") };
    }),
  };
}

/** `onConfigChange` runs after a change of what `GET /v1/config` answers. */
export function siteControls(
  admin: string,
  { all, ask, change, read }: AccountCalls,
  onConfigChange: () => void,
): SiteControls {
  const [storages, pages, settings] = [`${admin}/storages`, `${admin}/pages`, `${admin}/settings`];
  return {
    storages: (signal) => all(storages, readStorage, signal),
    turnStorage: (name, enabled) =>
      change("PATCH", `${storages}/${encodeURIComponent(name)}`, { enabled }),
    pages: (signal) => all(pages, readSitePage, signal),
    savePage: async (name, { content, enabled }) => {
      const page = readSitePage(await ask("PUT", `${pages}/${name}`, { content, enabled }));
      onConfigChange();
      return page;
    },
    settings: async (signal) => readSettings(await read(settings, signal)),
    changeSettings: async (changes) => {
      const changed = readSettings(await ask("PATCH", settings, { ...changes }));
      onConfigChange();
      return changed;
    },
    stats: async (signal) => readStats(await read(`${admin}/stats`, signal)),
  };
}
