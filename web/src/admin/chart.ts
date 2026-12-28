import type { DayOfUploads, FileTotal } from "@/admin/site";

/** The top of a scale that starts at 0: 2, 4, 10 or 20, 40, 100 and so on, so its middle is a whole number. */
export function scaleTop(highest: number): number {
  const power = 10 ** Math.floor(Math.log10(Math.max(highest, 1)));
  const step = [2, 4, 10].find((candidate) => candidate * power >= highest) ?? 10;
  return step * power;
}

export function sumOf(totals: readonly FileTotal[]): FileTotal {
  return totals.reduce<FileTotal>(
    (sum, { count, size }) => ({ count: sum.count + count, size: sum.size + size }),
    { count: 0, size: 0 },
  );
}

/** The date of a day that starts at midnight in UTC. */
export function formatDay({ day }: DayOfUploads, dateStyle: "long" | "short"): string {
  const parts =
    dateStyle === "long"
      ? ({ month: "long", day: "numeric" } as const)
      : ({ month: "short", day: "numeric" } as const);
  return new Intl.DateTimeFormat("en", { ...parts, timeZone: "UTC" }).format(day * 1000);
}
