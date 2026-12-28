const UNITS = ["B", "kB", "MB", "GB", "TB"];

/** JavaScript rounds the numbers above this one. */
const LARGEST = 2 ** 53;

/** Reads a size that somebody typed, such as "1.5 GB". A text that is not a size gives nothing. */
export function parseSize(text: string): number | undefined {
  const [, digits = "", unit = ""] = /^(\d+(?:[.,]\d+)?)\s*([a-z]+)$/i.exec(text.trim()) ?? [];
  const power = UNITS.findIndex((name) => name.toLowerCase() === unit.toLowerCase());
  const size = Math.round(Number(digits.replace(",", ".")) * 1000 ** power);
  return power !== -1 && size < LARGEST ? size : undefined;
}

/** Writes a size without rounding it, so `parseSize` reads the same one. */
export function writeSize(bytes: number): string {
  const power = UNITS.findLastIndex((_, index) => index === 0 || bytes >= 1000 ** index);
  return `${bytes / 1000 ** power} ${UNITS[power]}`;
}

/** Reads a field that can stay empty. An empty one gives `null`, and a mistake gives nothing. */
export function sizeOf(text: string): number | null | undefined {
  return text.trim() === "" ? null : parseSize(text);
}

export const SIZE_MISTAKE = "Enter a size such as 5 GB or 500 MB.";
