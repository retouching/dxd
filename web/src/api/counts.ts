import { accountCalls } from "@/api/accountCalls";
import type { WithSession } from "@/api/visitor";
import type { CountedList, Counts } from "@/library/counts";

/** Counts the items of the account, and the ones of the site for an admin. */
export type LoadCounts = (admin: boolean) => Promise<Counts>;

const OWN = [
  ["files", "/v1/me/files"],
  ["albums", "/v1/me/albums"],
] as const satisfies readonly (readonly [CountedList, string])[];

const EVERYONE = [
  ["allAccounts", "/v1/admin/accounts"],
  ["allFiles", "/v1/admin/files"],
  ["allAlbums", "/v1/admin/albums"],
  ["invites", "/v1/admin/invites"],
  ["blocks", "/v1/admin/ip-blocks"],
] as const satisfies readonly (readonly [CountedList, string])[];

export function counter(address: string, withAccount: WithSession): LoadCounts {
  const { total } = accountCalls(withAccount);
  return async (admin) => {
    const lists = admin ? [...OWN, ...EVERYONE] : OWN;
    const totals = await Promise.allSettled(lists.map(([, path]) => total(`${address}${path}`)));
    return Object.fromEntries(
      lists.flatMap(([name], index) => {
        const found = totals[index];
        return found?.status === "fulfilled" ? [[name, found.value]] : [];
      }),
    );
  };
}
