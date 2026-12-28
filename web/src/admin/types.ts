import type { SiteAccess } from "@/admin/access";
import type { SiteAccounts } from "@/admin/accounts";
import type { SiteContent } from "@/admin/content";

/** What only admins can do. */
export interface Administration {
  accounts: SiteAccounts;
  content: SiteContent;
  access: SiteAccess;
}
