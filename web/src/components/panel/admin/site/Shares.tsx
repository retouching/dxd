import type { ComponentChildren, VNode } from "preact";

export interface Share {
  id: string;
  name: ComponentChildren;
  /** The amount, in words. */
  text: string;
  /** From 0 to 1. */
  part: number;
}

/** Amounts to compare, each with a line whose length is its part. */
export function Shares({ label, rows }: { label: string; rows: readonly Share[] }): VNode {
  return (
    <ul aria-label={label} className="grid gap-2">
      {rows.map(({ id, name, text, part }) => (
        <li key={id} className="grid gap-1">
          <div className="flex flex-wrap justify-between gap-x-3">
            <span className="min-w-0 wrap-anywhere">{name}</span>
            <span className="tabular-nums">{text}</span>
          </div>
          <div aria-hidden="true" className="bg-tile flex h-2">
            <span className="bg-accent-dark marked" style={{ width: `${100 * part}%` }} />
          </div>
        </li>
      ))}
    </ul>
  );
}
