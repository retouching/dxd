import type { Account } from "@/account/types";

export type StorageLevel = "normal" | "high" | "full";

interface StorageUse {
  /** The share of the limit, from 0 to 100. */
  percent: number;
  level: StorageLevel;
}

/** How much of its limit an account uses. The site refuses a file that goes past the limit, so full starts before 100%. */
export function storageUse({ used, limit }: Account["storage"]): StorageUse | null {
  if (limit === null) {
    return null;
  }
  const percent = limit === 0 ? 100 : Math.min(100, (100 * used) / limit);
  if (percent >= 95) {
    return { percent, level: "full" };
  }
  return { percent, level: percent >= 75 ? "high" : "normal" };
}
