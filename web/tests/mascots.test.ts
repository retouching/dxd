import { describe, expect, it, vi } from "vitest";
import { chooseMascot, MASCOTS, type Mascot } from "@/mascots";

describe("chooseMascot", () => {
  it.each(MASCOTS)("gives $name for the key $key", (mascot) => {
    expect(chooseMascot(mascot.key)).toBe(mascot);
  });

  it.each(MASCOTS)("starts the name of the site on a whole pixel beside $name", ({ figure }) => {
    expect((figure.beside[0] - figure.left) % 2).toBe(0);
  });

  it("can start a visit with each of them", async () => {
    const random = vi.spyOn(Math, "random");
    const chosen: Mascot[] = [];
    for (const index of MASCOTS.keys()) {
      random.mockReturnValue((index + 0.5) / MASCOTS.length);
      vi.resetModules();
      const visit = await import("@/mascots");
      chosen.push(visit.chooseMascot());
    }
    expect(chosen).toEqual(MASCOTS);
  });

  it("keeps the one of the last page", () => {
    const asked = chooseMascot("koneko");
    expect(chooseMascot()).toBe(asked);
    expect(chooseMascot("nobody")).toBe(asked);
  });
});
