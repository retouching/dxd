import type { SiteAccount } from "@/admin/accounts";
import { formatDate, formatSize } from "@/upload/format";

/** The storage of an account, in a few words. */
export function describeStorage({ storage_used: used, storage_limit: limit }: SiteAccount): string {
  return limit === null ? formatSize(used) : `${formatSize(used)} of ${formatSize(limit)}`;
}

/** The storage that an account can use. */
export function describeLimit({ role, storage_limit: limit }: SiteAccount): string {
  if (limit !== null) {
    return `${formatSize(limit)} of storage`;
  }
  return role === "user" ? "with the storage limit of the site" : "without a storage limit";
}

/** What the account cannot do, if there is something. */
export function describeSanction({
  banned,
  blocked,
}: Pick<SiteAccount, "banned" | "blocked">): string | undefined {
  if (banned) {
    return `Banned${describeEnd(banned.until)}`;
  }
  return blocked ? `Uploads blocked${describeEnd(blocked.until)}` : undefined;
}

/** When a block or a ban ends, after its name. */
export function describeEnd(until: number | null): string {
  return until === null ? "" : ` until ${formatDate(until)}`;
}
