import type { ReactElement } from "react";

const COLORS = {
  accent: "text-accent",
  warning: "text-warning",
  alert: "text-alert",
} as const;

interface BarProps {
  /** From 0 to 100. */
  percent: number;
  color?: keyof typeof COLORS;
}

/** A bar that ends in loose pixels. It has no name: put it in a progress bar, or next to a text that gives its value. */
export function Bar({ percent, color = "accent" }: BarProps): ReactElement {
  return (
    <div className={`border-ink flex h-5 overflow-hidden border-2 bg-white ${COLORS[color]}`}>
      <span className="marked shrink-0 bg-current" style={{ width: `${percent}%` }} />
      <span className="progress-edge w-6 shrink-0 forced-colors:hidden" />
    </div>
  );
}
