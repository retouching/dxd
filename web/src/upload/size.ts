export const SIZE_UNITS = ["kB", "MB", "GB", "TB"] as const;

/** A size as a form shows it. An empty amount is no size. */
export interface TypedSize {
  amount: string;
  unit: (typeof SIZE_UNITS)[number];
}

export const NO_SIZE: TypedSize = { amount: "", unit: "MB" };

/** JavaScript rounds the numbers above this one. */
const LARGEST = 2 ** 53;

function bytesIn(unit: TypedSize["unit"]): number {
  return 1000 ** (SIZE_UNITS.indexOf(unit) + 1);
}

/** Writes a size in the unit that is the easiest to read, with two decimals at most. */
export function writeSize(bytes: number | null): TypedSize {
  if (bytes === null) {
    return NO_SIZE;
  }
  const unit = SIZE_UNITS.findLast((name) => bytes >= bytesIn(name)) ?? (bytes ? "kB" : "MB");
  return { amount: String(Number((bytes / bytesIn(unit)).toFixed(2))), unit };
}

/** Reads what somebody typed. A mistake gives nothing. A size that did not change since `before` keeps the bytes that `writeSize` rounded. */
export function readSize(typed: TypedSize, before?: number | null): number | null | undefined {
  if (before !== undefined) {
    const { amount, unit } = writeSize(before);
    if (typed.amount === amount && typed.unit === unit) {
      return before;
    }
  }
  const amount = typed.amount.trim();
  if (amount === "") {
    return null;
  }
  if (!/^\d+(?:\.\d+|,\d{1,2})?$/.test(amount)) {
    return undefined; // "1,500" can be a thousand and a half, or one and a half
  }
  const size = Math.round(Number(amount.replace(",", ".")) * bytesIn(typed.unit));
  return size < LARGEST ? size : undefined;
}

export const SIZE_MISTAKE = "Enter a number such as 50 or 1.5.";
