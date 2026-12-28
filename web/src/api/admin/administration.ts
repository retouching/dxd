import type { Administration } from "@/admin/types";
import { accountCalls } from "@/api/accountCalls";
import { siteAccess } from "@/api/admin/access";
import { siteAccounts } from "@/api/admin/accounts";
import { siteContent } from "@/api/admin/content";
import type { WithSession } from "@/api/visitor";

export function administration(address: string, withAccount: WithSession): Administration {
  const admin = `${address}/v1/admin`;
  const calls = accountCalls(withAccount);
  return {
    accounts: siteAccounts(admin, calls),
    content: siteContent(address, calls),
    access: siteAccess(admin, calls),
  };
}
