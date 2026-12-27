import { describe, expect, it, vi } from "vitest";
import { LINES, pickLine } from "@/components/lost/lines";
import { MASCOTS } from "@/mascots";

describe.each(MASCOTS)("the lines of $name", ({ key }) => {
  it("fit in the window", () => {
    for (const line of LINES[key]) {
      expect(line.length).toBeLessThanOrEqual(90);
      expect(line).toMatch(/^[\x20-\x7e]+$/); // the pixel fonts have few other characters
    }
  });

  it("never come twice in a row", () => {
    const random = vi.spyOn(Math, "random");
    for (const line of LINES[key]) {
      for (const value of [0, 0.5, 0.999]) {
        random.mockReturnValue(value);
        expect(LINES[key]).toContain(pickLine(key, line));
        expect(pickLine(key, line)).not.toBe(line);
      }
    }
  });
});
