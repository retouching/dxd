import { describe, expect, it } from "vitest";
import { storageUse } from "@/account/storage";

describe("the storage of an account", () => {
  it.each([
    [0, 1000, 0, "normal"],
    [749, 1000, 74.9, "normal"],
    [750, 1000, 75, "high"],
    [949, 1000, 94.9, "high"],
    [950, 1000, 95, "full"],
    [1200, 1000, 100, "full"],
    [0, 0, 100, "full"],
  ])("with %i bytes of %i is at %f%%, %s", (used, limit, percent, level) => {
    const use = storageUse({ used, limit });
    expect(use?.percent).toBeCloseTo(percent);
    expect(use?.level).toBe(level);
  });

  it("is never full without a limit", () => {
    expect(storageUse({ used: 1000, limit: null })).toBeNull();
  });
});
