import { describe, expect, it } from "vitest";
import { defaultOptions, describeOptions } from "@/upload/options";
import type { Limits, UploadOptions } from "@/upload/types";

const DAY = 86400;

const LIMITS: Limits = { max_size: null, min_duration: DAY, max_duration: null, permanent: true };

function options(limits: Partial<Limits>): UploadOptions {
  return defaultOptions({ ...LIMITS, ...limits });
}

describe("the default options", () => {
  it("are public, for 7 days, without a password", () => {
    expect(options({})).toEqual({
      visibility: "public",
      password: "",
      duration: 7 * DAY,
      removeMetadata: false,
    });
  });

  it.each([
    [{ max_duration: 365 * DAY }, 7],
    [{ max_duration: 2 * DAY }, 2],
    [{ min_duration: 10 * DAY }, 30],
  ])("stay within the limits %o", (limits, days) => {
    expect(options(limits).duration).toBe(days * DAY);
  });
});

it.each([
  [{}, "Public, 7 days, no password"],
  [{ duration: DAY, removeMetadata: true }, "Public, 1 day, no password, no metadata"],
  [{ duration: null }, "Public, permanent, no password"],
  [{ visibility: "private" as const }, "Private, 7 days, with a password"],
])("describes %o", (change, text) => {
  expect(describeOptions({ ...options({}), ...change })).toBe(text);
});
