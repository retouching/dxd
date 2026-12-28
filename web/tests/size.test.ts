import { expect, it } from "vitest";
import { parseSize, sizeOf, writeSize } from "@/upload/size";

it.each([
  ["5 GB", 5_000_000_000],
  ["5gb", 5_000_000_000],
  [" 1.5 TB ", 1_500_000_000_000],
  ["0,25 MB", 250_000],
  ["88 kB", 88_000],
  ["0 B", 0],
  ["5", undefined],
  ["GB", undefined],
  ["-5 GB", undefined],
  ["5 GiB", undefined],
  ["99999999 TB", undefined],
])("reads %j", (text, size) => {
  expect(parseSize(text)).toBe(size);
});

it("reads an empty field as no size", () => {
  expect(sizeOf(" ")).toBeNull();
  expect(sizeOf("five")).toBeUndefined();
});

it.each([
  [0, "0 B"],
  [999, "999 B"],
  [5_000_000_000, "5 GB"],
  [5_368_709_120, "5.36870912 GB"],
  [1_234_567_890_123_456, "1234.567890123456 TB"],
])("writes %d in full, then reads the same size", (bytes, text) => {
  expect(writeSize(bytes)).toBe(text);
  expect(parseSize(text)).toBe(bytes);
});
