import type { FileTotal } from "@/admin/site";
import { CATEGORIES } from "@/library/types";
import type { MockAccounts } from "../accounts";
import { type MockAnswer, type MockRequest, ok } from "../answer";
import type { MockFile, MockLibrary } from "../library";
import { idOf } from "./accounts";
import type { MockSite } from "./site";

const NONE: FileTotal = { count: 0, size: 0 };

function add(one: FileTotal, other: FileTotal = NONE): FileTotal {
  return { count: one.count + other.count, size: one.size + other.size };
}

/** Answers the statistics of the site. */
export function statsRoutes(
  { method, path }: MockRequest,
  accounts: MockAccounts,
  library: MockLibrary,
  site: MockSite,
): MockAnswer | undefined {
  if (method !== "GET" || path !== "/v1/admin/stats") {
    return undefined;
  }
  const count = (keep: (file: MockFile) => boolean): FileTotal =>
    library.files.filter(keep).reduce((sum, { size = 1000 }) => add(sum, { count: 1, size }), NONE);
  const categories = Object.fromEntries(
    CATEGORIES.map((name) => [
      name,
      add(
        count(({ category = "other" }) => category === name),
        site.unlisted[name],
      ),
    ]),
  );
  const total = Object.values(categories).reduce((sum, one) => add(sum, one), NONE);
  const disks = site.storages.reduce((sum, { disk_total: size }) => sum + (size ?? 0), 0);
  const top = accounts.all
    .map((one) => ({
      id: idOf(one),
      username: one.username,
      storage_used: library.used(one.username) + (one.elsewhere ?? 0),
    }))
    .toSorted((one, other) => other.storage_used - one.storage_used)
    .slice(0, 10);
  return ok({
    version: "2.0.0",
    storage: {
      used: site.storages.reduce((sum, { used }) => sum + used, 0),
      capacity: site.settings.total_storage ?? disks,
      anonymous_used: count(({ owner }) => owner === null).size,
      storages: site.storages,
    },
    files: {
      total,
      private: count(({ password }) => password !== undefined),
      permanent: count(({ expires_at: end = null }) => end === null),
      categories,
    },
    accounts: {
      total: accounts.all.length,
      blocked: accounts.all.filter(({ blocked }) => blocked).length,
      banned: accounts.all.filter(({ banned }) => banned).length,
      top,
    },
    daily: site.daily,
  });
}
