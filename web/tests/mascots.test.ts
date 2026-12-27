import { describe, expect, it, vi } from "vitest";
import { chooseMascot, MASCOTS } from "@/mascots";

describe("chooseMascot", () => {
  it.each(MASCOTS)("gives $name for the key $key", (mascot) => {
    expect(chooseMascot(mascot.key)).toBe(mascot);
  });

  it("can give each of them without a key", () => {
    const random = vi.spyOn(Math, "random");
    const chosen = MASCOTS.map((_, index) => {
      random.mockReturnValue((index + 0.5) / MASCOTS.length);
      return chooseMascot();
    });
    expect(chosen).toEqual(MASCOTS);
  });

  it("ignores an unknown key", () => {
    expect(MASCOTS).toContain(chooseMascot("nobody"));
  });
});
