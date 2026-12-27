import { describe, expect, it } from "vitest";
import { durations, extensionOf, formatDate, formatDuration, formatSize } from "@/upload/format";

const DAY = 86400;

describe("formatSize", () => {
  it.each([
    [0, "0 bytes"],
    [1, "1 byte"],
    [999, "999 bytes"],
    [1000, "1 kB"],
    [1_248_903, "1.2 MB"],
    [250_000_000, "250 MB"],
    [5_000_000_000, "5 GB"],
    [3_000_000_000_000_000, "3,000 TB"],
  ])("writes %i as %s", (bytes, text) => {
    expect(formatSize(bytes)).toBe(text);
  });
});

describe("formatDuration", () => {
  it("counts days", () => {
    expect(formatDuration(DAY)).toBe("1 day");
    expect(formatDuration(7 * DAY)).toBe("7 days");
  });
});

describe("formatDate", () => {
  it("reads seconds", () => {
    expect(formatDate(Date.UTC(2027, 0, 3, 12) / 1000)).toBe("January 3, 2027");
  });
});

describe("durations", () => {
  it("stays between the minimum and the maximum", () => {
    expect(durations(DAY, 7 * DAY)).toEqual([DAY, 3 * DAY, 7 * DAY]);
    expect(durations(3 * DAY, 30 * DAY)).toEqual([3 * DAY, 7 * DAY, 30 * DAY]);
  });

  it("ends with an unusual maximum", () => {
    expect(durations(DAY, 10 * DAY)).toEqual([DAY, 3 * DAY, 7 * DAY, 10 * DAY]);
  });

  it("offers every usual duration without a maximum", () => {
    expect(durations(DAY, null).at(-1)).toBe(365 * DAY);
  });
});

describe("extensionOf", () => {
  it.each([
    ["photo.png", "PNG"],
    ["archive.tar.gz", "GZ"],
    ["README", "FILE"],
    [".env", "FILE"],
    ["notes.markdown", "FILE"],
  ])("shows %s as %s", (name, text) => {
    expect(extensionOf(name)).toBe(text);
  });
});
