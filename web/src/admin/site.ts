import type { CATEGORIES } from "@/library/types";
import type { PageName, TextPage } from "@/pages/types";
import type { SiteConfig } from "@/upload/types";

/** A disk of the server where files go. */
export interface SiteStorage {
  name: string;
  /** It takes new files. */
  enabled: boolean;
  /** The size of its files. */
  used: number;
  /** The free space of its disk, or `null` when the disk does not answer. */
  disk_free: number | null;
  disk_total: number | null;
}

export interface SitePage extends TextPage {
  /** Anyone can read it. */
  enabled: boolean;
}

/** What admins can change about the whole site. The durations are in seconds, and `null` is no limit. */
export interface SiteSettings {
  registration_mode: SiteConfig["registration_mode"];
  anonymous_uploads: boolean;
  user_permanent_files: boolean;
  anonymous_max_duration: number;
  user_max_duration: number;
  admin_max_duration: number;
  anonymous_max_size: number | null;
  user_max_size: number | null;
  admin_max_size: number | null;
  total_storage: number | null;
  user_storage: number | null;
  anonymous_storage: number | null;
  /** Uploads per hour from one address. */
  anonymous_upload_limit: number;
  /** Extensions such as "exe", or types such as "image/png". */
  blocked_types: readonly string[];
}

export interface FileTotal {
  count: number;
  size: number;
}

export interface DayOfUploads extends FileTotal {
  /** When the day starts in UTC. */
  day: number;
}

/** The numbers of the site. The server counts them again every minute. */
export interface SiteStats {
  version: string;
  storage: {
    used: number;
    /** The limit of the site, or the size of its disks. */
    capacity: number;
    anonymous_used: number;
    storages: readonly SiteStorage[];
  };
  files: {
    total: FileTotal;
    private: FileTotal;
    permanent: FileTotal;
    categories: Readonly<Record<(typeof CATEGORIES)[number], FileTotal>>;
  };
  accounts: {
    total: number;
    blocked: number;
    banned: number;
    /** The ones that use the most storage. */
    top: readonly { id: string; username: string; storage_used: number }[];
  };
  /** The last 30 days, the first one first. */
  daily: readonly DayOfUploads[];
}

/** The site itself. Every function rejects with an error whose message can be shown. */
export interface SiteControls {
  storages: (signal: AbortSignal) => Promise<readonly SiteStorage[]>;
  /** Sends new files to a storage, or keeps them away from it. */
  turnStorage: (name: string, enabled: boolean) => Promise<void>;
  pages: (signal: AbortSignal) => Promise<readonly SitePage[]>;
  savePage: (name: PageName, change: Pick<SitePage, "content" | "enabled">) => Promise<SitePage>;
  settings: (signal: AbortSignal) => Promise<SiteSettings>;
  /** Only changes the settings that it gets, and answers with all of them. */
  changeSettings: (changes: Partial<SiteSettings>) => Promise<SiteSettings>;
  stats: (signal: AbortSignal) => Promise<SiteStats>;
}
