import type { DayOfUploads, FileTotal, SitePage, SiteSettings, SiteStorage } from "@/admin/site";
import type { ListedFile } from "@/library/types";
import { PAGE_NAMES, type PageName } from "@/pages/types";
import type { SiteConfig } from "@/upload/types";
import { seconds } from "../answer";

const DAY = 86_400;
const DAYS = 30;

export interface MockBlock {
  id: string;
  range: string;
  until: number | null;
  created_at?: number;
}

/** What admins can change on the site. */
export interface MockSiteOptions {
  blocks?: readonly MockBlock[];
  /** In the order of the config of the server. */
  storages?: readonly SiteStorage[];
  /** The text of the pages. The config says which ones are online. */
  pages?: Readonly<Partial<Record<PageName, string>>>;
  settings?: Partial<SiteSettings>;
  /** Files that count in the statistics, but that no list has. */
  unlisted?: Readonly<Partial<Record<ListedFile["category"], FileTotal>>>;
  /** The uploads of the last days, today last. */
  daily?: readonly FileTotal[];
}

const STORAGE: SiteStorage = {
  name: "main",
  enabled: true,
  used: 0,
  disk_free: 1_000_000_000_000,
  disk_total: 1_000_000_000_000,
};

function settingsOf({ registration_mode, anonymous_uploads, limits }: SiteConfig): SiteSettings {
  const { anonymous, user } = limits;
  return {
    registration_mode,
    anonymous_uploads,
    user_permanent_files: user.permanent,
    anonymous_max_duration: anonymous.max_duration ?? 7 * DAY,
    user_max_duration: user.max_duration ?? 365 * DAY,
    admin_max_duration: 365 * DAY,
    anonymous_max_size: anonymous.max_size,
    user_max_size: user.max_size,
    admin_max_size: null,
    total_storage: null,
    user_storage: null,
    anonymous_storage: null,
    anonymous_upload_limit: 30,
    blocked_types: [
      ...["bat", "cmd", "com", "cpl", "dll", "exe", "jar", "js", "jse", "lnk", "msi", "pif"],
      ...["ps1", "scr", "vbe", "vbs", "wsf"],
      "application/vnd.microsoft.portable-executable",
      "application/x-ms-installer",
      "application/x-ms-shortcut",
      "application/x-elf",
      "application/x-executable",
      "application/x-mach-binary",
      "application/x-java-applet",
    ],
  };
}

/** The state of the site, next to its accounts and its files. */
export class MockSite {
  blocks: readonly MockBlock[];
  storages: readonly SiteStorage[];
  pages: readonly SitePage[];
  settings: SiteSettings;
  readonly unlisted: NonNullable<MockSiteOptions["unlisted"]>;
  readonly #daily: readonly FileTotal[];
  readonly #config: SiteConfig;
  #count = 0;

  constructor(
    config: SiteConfig,
    {
      blocks = [],
      storages = [STORAGE],
      pages = {},
      settings,
      unlisted = {},
      daily = [],
    }: MockSiteOptions,
  ) {
    this.blocks = blocks;
    this.storages = storages;
    this.pages = PAGE_NAMES.map((name) => ({
      name,
      content: pages[name] ?? "",
      enabled: config.pages.includes(name),
      updated_at: pages[name] === undefined ? 0 : seconds() - 40 * DAY,
    }));
    this.settings = { ...settingsOf(config), ...settings };
    this.unlisted = unlisted;
    this.#daily = daily;
    this.#config = config;
  }

  /** What everyone can know about the site. */
  get config(): SiteConfig {
    const { settings } = this;
    const { anonymous, user } = this.#config.limits;
    return {
      ...this.#config,
      registration_mode: settings.registration_mode,
      anonymous_uploads: settings.anonymous_uploads,
      limits: {
        anonymous: {
          ...anonymous,
          max_size: settings.anonymous_max_size,
          max_duration: settings.anonymous_max_duration,
        },
        user: {
          ...user,
          max_size: settings.user_max_size,
          max_duration: settings.user_max_duration,
          permanent: settings.user_permanent_files,
        },
      },
      pages: this.pages.filter(({ enabled }) => enabled).map(({ name }) => name),
    };
  }

  /** The last 30 days in UTC, with the ones that have no upload. */
  get daily(): readonly DayOfUploads[] {
    const today = seconds() - (seconds() % DAY);
    return Array.from({ length: DAYS }, (_, index) => {
      const before = DAYS - 1 - index;
      return { count: 0, size: 0, ...this.#daily.at(-1 - before), day: today - before * DAY };
    });
  }

  /** Blocks a range. The end of a range that is already blocked changes. */
  block(range: string, until: number | null): MockBlock {
    this.#count += 1;
    const before = this.blocks.find((other) => other.range === range);
    const block = { id: `block-${this.#count}`, created_at: seconds(), ...before, range, until };
    this.blocks = [block, ...this.blocks.filter((other) => other !== before)];
    return block;
  }

  unblock(id: string): boolean {
    const before = this.blocks.length;
    this.blocks = this.blocks.filter((block) => block.id !== id);
    return this.blocks.length < before;
  }

  turnStorage(name: string, enabled: boolean): SiteStorage | undefined {
    this.storages = this.storages.map((one) => (one.name === name ? { ...one, enabled } : one));
    return this.storages.find((one) => one.name === name);
  }

  savePage(name: string, content: string, enabled: boolean): SitePage | undefined {
    this.pages = this.pages.map((page) =>
      page.name === name ? { ...page, content, enabled, updated_at: seconds() } : page,
    );
    return this.pages.find((page) => page.name === name);
  }
}
