import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

describe("licenses", () => {
  it.each([
    ["dejavu.txt", "Bitstream Vera Fonts Copyright"],
    ["jacquard.txt", "SIL Open Font License, Version 1.1"],
    ["tailwindcss.txt", "MIT License"],
  ])("ship %s with the site", (name, text) => {
    expect(readFileSync(`public/licenses/${name}`, "utf8")).toContain(text);
  });
});
