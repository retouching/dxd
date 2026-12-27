const DAY = 86400;

const units = ["byte", "kilobyte", "megabyte", "gigabyte", "terabyte"];

export function formatSize(bytes: number): string {
  let value = bytes;
  let unit = 0;
  while (value >= 1000 && unit < units.length - 1) {
    value /= 1000;
    unit++;
  }
  return new Intl.NumberFormat("en", {
    style: "unit",
    unit: units[unit] ?? "byte",
    unitDisplay: unit ? "short" : "long",
    maximumFractionDigits: 1,
  }).format(value);
}

export function formatDuration(seconds: number): string {
  return new Intl.NumberFormat("en", { style: "unit", unit: "day", unitDisplay: "long" }).format(
    seconds / DAY,
  );
}

export function formatDate(seconds: number): string {
  return new Intl.DateTimeFormat("en", { dateStyle: "long" }).format(seconds * 1000);
}

/** The durations to offer, up to a maximum that is always the last one. */
export function durations(min: number, max: number | null): number[] {
  const usual = [1, 3, 7, 30, 90, 365]
    .map((days) => days * DAY)
    .filter((value) => value >= min && (max === null || value <= max));
  return max === null || usual.includes(max) ? usual : [...usual, max];
}

/** The extension that a file shows in the place of its picture. */
export function extensionOf(name: string): string {
  const extension = /[^.]\.([a-z0-9]{1,4})$/i.exec(name)?.[1];
  return extension?.toUpperCase() ?? "FILE";
}
