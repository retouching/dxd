import type { LoadList } from "@/library/types";

/** A block or a ban. `null` means that it has no end. */
export interface Sanction {
  until: number | null;
}

/** An account, as admins see it. */
export interface SiteAccount {
  id: string;
  username: string;
  role: "user" | "admin" | "root";
  two_factor: boolean;
  storage_used: number;
  /** `null` gives the limit of the site to a user, and no limit to an admin. */
  storage_limit: number | null;
  /** It cannot upload. */
  blocked: Sanction | null;
  /** It cannot log in. */
  banned: Sanction | null;
  created_at: number;
}

/** What admins choose for an account. */
export interface AccountChoices {
  username: string;
  role: "user" | "admin";
  storage_limit: number | null;
}

/** A link that nothing shows again. */
export interface ResetLink {
  url: string;
  expires_at: number;
}

/** The accounts of the site. The functions that change one reject with an error whose message can be shown, or with a SudoRequiredError. */
export interface SiteAccounts {
  list: LoadList<SiteAccount>;
  one: (id: string, signal: AbortSignal) => Promise<SiteAccount>;
  create: (account: AccountChoices & { password: string }) => Promise<SiteAccount>;
  change: (id: string, choices: AccountChoices) => Promise<void>;
  remove: (id: string) => Promise<void>;
  /** Refuses its uploads for some seconds. `null` never ends. */
  block: (id: string, duration: number | null) => Promise<void>;
  unblock: (id: string) => Promise<void>;
  /** Refuses its logins for some seconds. `null` never ends. */
  ban: (id: string, duration: number | null, deleteFiles: boolean) => Promise<void>;
  unban: (id: string) => Promise<void>;
  deleteFiles: (id: string) => Promise<void>;
  /** Creates a link that replaces the previous one. */
  resetPassword: (id: string) => Promise<ResetLink>;
  removeTwoFactor: (id: string) => Promise<void>;
  removePasskeys: (id: string) => Promise<void>;
  revokeKey: (id: string) => Promise<void>;
}
