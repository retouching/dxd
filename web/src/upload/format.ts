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

/** A short time to wait, in seconds or in minutes. */
export function formatWait(seconds: number): string {
  const [value, unit] = seconds < 60 ? [seconds, "second"] : [Math.ceil(seconds / 60), "minute"];
  return new Intl.NumberFormat("en", { style: "unit", unit, unitDisplay: "long" }).format(value);
}

export function formatDate(seconds: number): string {
  return new Intl.DateTimeFormat("en", { dateStyle: "long" }).format(seconds * 1000);
}

/** A date for narrow places. */
export function formatShortDate(seconds: number): string {
  return new Intl.DateTimeFormat("en", { dateStyle: "medium" }).format(seconds * 1000);
}

/** How long something lasts. */
export function formatEnd(end: number | null, format = formatDate): string {
  return end === null ? "permanent" : `until ${format(end)}`;
}

export function formatCount(count: number, one: string, several = `${one}s`): string {
  return `${new Intl.NumberFormat("en").format(count)} ${count === 1 ? one : several}`;
}

/** The durations to offer, up to a maximum that is always the last one. */
export function durations(min: number, max: number | null): number[] {
  const usual = [1, 3, 7, 30, 90, 365]
    .map((days) => days * DAY)
    .filter((value) => value >= min && (max === null || value <= max));
  return max === null || usual.includes(max) ? usual : [...usual, max];
}
