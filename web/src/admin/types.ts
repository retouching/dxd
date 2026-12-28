import type { SiteAccounts } from "@/admin/accounts";

/** What only admins can do. */
export interface Administration {
  accounts: SiteAccounts;
}
