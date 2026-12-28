import type { Sanction, SiteAccount, SiteAccounts } from "@/admin/accounts";
import type { AccountCalls } from "@/api/accountCalls";
import type { Fields } from "@/api/fields";

function readSanction(sanction: Fields | null): Sanction | null {
  return sanction && { until: sanction.numberOrNull("until") };
}

function readSiteAccount(account: Fields): SiteAccount {
  return {
    id: account.text("id"),
    username: account.text("username"),
    role: account.choice("role", ["user", "admin", "root"]),
    two_factor: account.flag("two_factor"),
    storage_used: account.number("storage_used"),
    storage_limit: account.numberOrNull("storage_limit"),
    blocked: readSanction(account.objectOrNull("blocked")),
    banned: readSanction(account.objectOrNull("banned")),
    created_at: account.number("created_at"),
  };
}

/** The time after a number of seconds, for the server. */
export function endAfter(duration: number | null): number | null {
  return duration === null ? null : Math.floor(Date.now() / 1000) + duration;
}

export function siteAccounts(admin: string, calls: AccountCalls): SiteAccounts {
  const { ask, change, pages, read } = calls;
  const accounts = `${admin}/accounts`;
  const urlOf = (id: string): string => `${accounts}/${encodeURIComponent(id)}`;

  return {
    list: pages(accounts, readSiteAccount),
    one: async (id, signal) => readSiteAccount(await read(urlOf(id), signal)),
    create: async (account) => readSiteAccount(await ask("POST", accounts, { ...account })),
    change: (id, choices) => change("PATCH", urlOf(id), { ...choices }),
    remove: (id) => change("DELETE", urlOf(id)),
    block: (id, duration) => change("PUT", `${urlOf(id)}/block`, { until: endAfter(duration) }),
    unblock: (id) => change("DELETE", `${urlOf(id)}/block`),
    ban: (id, duration, deleteFiles) =>
      change("PUT", `${urlOf(id)}/ban`, { until: endAfter(duration), delete_files: deleteFiles }),
    unban: (id) => change("DELETE", `${urlOf(id)}/ban`),
    deleteFiles: (id) => change("DELETE", `${urlOf(id)}/files`),
    resetPassword: async (id) => {
      const link = await ask("POST", `${urlOf(id)}/password-reset`);
      return { url: link.text("url"), expires_at: link.number("expires_at") };
    },
    removeTwoFactor: (id) => change("DELETE", `${urlOf(id)}/two-factor`),
    removePasskeys: (id) => change("DELETE", `${urlOf(id)}/passkeys`),
    revokeKey: (id) => change("DELETE", `${urlOf(id)}/api-key`),
  };
}
