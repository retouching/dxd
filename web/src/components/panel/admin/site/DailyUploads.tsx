import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { formatDay, scaleTop, sumOf } from "@/admin/chart";
import type { DayOfUploads, FileTotal } from "@/admin/site";
import { panelButton } from "@/components/panel/look";
import { formatCount, formatSize } from "@/upload/format";

function describe({ count, size }: FileTotal): string {
  return count === 0 ? "no file" : `${formatCount(count, "file")}, ${formatSize(size)}`;
}

/** The files of each of the last days. A table has the same numbers. */
export function DailyUploads({ days }: { days: readonly DayOfUploads[] }): VNode {
  const [pointed, setPointed] = useState<DayOfUploads>();
  const top = scaleTop(Math.max(...days.map(({ count }) => count)));
  const format = new Intl.NumberFormat("en").format;
  return (
    <>
      <p>
        {pointed
          ? `${formatDay(pointed, "long")}: ${describe(pointed)}`
          : `${days.length} days: ${describe(sumOf(days))}`}
      </p>
      <div aria-hidden="true" className="grid grid-cols-[auto_1fr] gap-x-2">
        <div className="flex h-40 flex-col justify-between text-right tabular-nums">
          {[top, top / 2, 0].map((value) => (
            <span key={value} className="-my-2.5">
              {format(value)}
            </span>
          ))}
        </div>
        <div className="border-ink relative flex h-40 border-b-2">
          <span className="border-tile-dark absolute inset-x-0 top-0 border-t" />
          <span className="border-tile-dark absolute inset-x-0 top-1/2 border-t" />
          {days.map((day) => (
            <div
              key={day.day}
              onPointerEnter={() => setPointed(day)}
              onPointerLeave={() => setPointed(undefined)}
              className="group relative flex grow basis-0 items-end px-px"
            >
              <span
                className={`marked w-full ${day === pointed ? "bg-accent" : "bg-accent-dark"} ${day.count > 0 ? "min-h-0.5" : ""}`}
                style={{ height: `${(100 * day.count) / top}%` }}
              />
            </div>
          ))}
        </div>
        <div className="col-start-2 mt-1 flex justify-between">
          {[days.at(0), days.at(-1)].map(
            (day) => day && <span key={day.day}>{formatDay(day, "short")}</span>,
          )}
        </div>
      </div>
      <details>
        <summary
          className={`${panelButton("other")} w-max cursor-default list-none [&::-webkit-details-marker]:hidden`}
        >
          Numbers of each day
        </summary>
        <table className="mt-2 w-full">
          <thead>
            <tr className="text-left">
              <th>Day, in UTC</th>
              <th className="text-right">Files</th>
              <th className="text-right">Size</th>
            </tr>
          </thead>
          <tbody>
            {days.toReversed().map((day) => (
              <tr key={day.day} className="border-ink border-t-2 border-dotted">
                <td className="py-1">{formatDay(day, "long")}</td>
                <td className="text-right tabular-nums">{format(day.count)}</td>
                <td className="text-right tabular-nums">{formatSize(day.size)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </details>
    </>
  );
}
