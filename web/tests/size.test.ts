import { expect, it } from "vitest";
import { NO_SIZE, readSize, type TypedSize, writeSize } from "@/upload/size";

const typed = (amount: string, unit: TypedSize["unit"] = "GB"): TypedSize => ({ amount, unit });

it.each([
  [typed("5"), 5_000_000_000],
  [typed(" 1.5 ", "TB"), 1_500_000_000_000],
  [typed("0,25", "MB"), 250_000],
  [typed("88", "kB"), 88_000],
  [typed("0"), 0],
  [typed(" "), null],
  [NO_SIZE, null],
  [typed("five"), undefined],
  [typed("5 GB"), undefined],
  [typed("1,500"), undefined],
  [typed("-5"), undefined],
  [typed("99999999", "TB"), undefined],
])("reads %j", (value, size) => {
  expect(readSize(value)).toBe(size);
});

it.each([
  [0, typed("0", "MB")],
  [999, typed("1", "kB")],
  [250_000_000, typed("250", "MB")],
  [5_000_000_000, typed("5")],
  [5_368_709_120, typed("5.37")],
  [50_000_000_000, typed("50")],
  [1_234_567_890_123_456, typed("1234.57", "TB")],
  [null, NO_SIZE],
])("writes %j in the unit that is the easiest to read", (bytes, value) => {
  expect(writeSize(bytes)).toEqual(value);
});

it("keeps every byte of a size that nobody changed", () => {
  expect(readSize(typed("5.37"), 5_368_709_120)).toBe(5_368_709_120);
  expect(readSize(typed("5.38"), 5_368_709_120)).toBe(5_380_000_000);
});
