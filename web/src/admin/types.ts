import type { SiteAccess } from "@/admin/access";
import type { SiteAccounts } from "@/admin/accounts";
import type { SiteContent } from "@/admin/content";
import type { SiteControls } from "@/admin/site";

/** What only admins can do. */
export interface Administration {
  accounts: SiteAccounts;
  content: SiteContent;
  access: SiteAccess;
  site: SiteControls;
}
