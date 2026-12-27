import { requestAnswer } from "@/api/request";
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
  async function count(path: string): Promise<number> {
    const answer = await withAccount((token) =>
      requestAnswer("GET", `${address}${path}?per_page=1`, { token }),
    );
    return answer.object("meta").number("total");
  }

  return async (admin) => {
    const lists = admin ? [...OWN, ...EVERYONE] : OWN;
    const totals = await Promise.allSettled(lists.map(([, path]) => count(path)));
    return Object.fromEntries(
      lists.flatMap(([name], index) => {
        const total = totals[index];
        return total?.status === "fulfilled" ? [[name, total.value]] : [];
      }),
    );
  };
}
