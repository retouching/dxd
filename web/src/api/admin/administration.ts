import type { Administration } from "@/admin/types";
import { accountCalls } from "@/api/accountCalls";
import { siteAccess } from "@/api/admin/access";
import { siteAccounts } from "@/api/admin/accounts";
import { siteContent } from "@/api/admin/content";
import { siteControls } from "@/api/admin/site";
import type { WithSession } from "@/api/visitor";

/** `onConfigChange` runs after a change of the settings that every page reads. */
export function administration(
  address: string,
  withAccount: WithSession,
  onConfigChange: () => void,
): Administration {
  const admin = `${address}/v1/admin`;
  const calls = accountCalls(withAccount);
  return {
    accounts: siteAccounts(admin, calls),
    content: siteContent(address, calls),
    access: siteAccess(admin, calls),
    site: siteControls(admin, calls, onConfigChange),
  };
}
