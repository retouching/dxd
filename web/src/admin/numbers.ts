/** Reads a whole number that somebody typed. Any other text gives nothing, and so does a number outside of the limits. */
export function readWhole(text: string, least: number, most: number): number | undefined {
  const typed = text.replaceAll(/[ ,]/g, "");
  const number = /^\d+$/.test(typed) ? Number(typed) : Number.NaN;
  return number >= least && number <= most ? number : undefined;
}

/** Says which numbers a field takes. */
export function wholeMistake(least: number, most: number): string {
  const [from, to] = [least, most].map((number) => new Intl.NumberFormat("en").format(number));
  return `Enter a whole number from ${from} to ${to}.`;
}
