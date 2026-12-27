import { describe, expect, it } from "vitest";
import { ringText } from "@/components/ringText";
import { RUNES } from "@/components/runes";

describe("ringText", () => {
  it("shows the slogan before the first file", () => {
    expect(ringText([])).toBe("kawaii·encrypted·file·hosting·dxd.moe·");
  });

  it("repeats one ID until the ring is full", () => {
    expect(ringText(["k2m9x4qd7a"])).toBe("k2m9x4qd7a·".repeat(3));
  });

  it("keeps the last three IDs", () => {
    expect(ringText(["aaaaaaaaaa", "bbbbbbbbbb", "cccccccccc", "dddddddddd"])).toBe(
      "aaaaaaaaaa·bbbbbbbbbb·cccccccccc·",
    );
  });

  it("only uses runes that have a drawing", () => {
    const text = `${ringText([])}abcdefghijklmnopqrstuvwxyz0123456789`;
    expect([...text].filter((rune) => !(rune in RUNES))).toEqual([]);
  });
});
