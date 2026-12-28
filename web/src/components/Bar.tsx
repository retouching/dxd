import type { ReactElement } from "react";
import type { StorageLevel } from "@/account/storage";

const COLORS: Readonly<Record<StorageLevel, string>> = {
  normal: "text-accent",
  high: "text-warning",
  full: "text-alert",
};

interface BarProps {
  /** From 0 to 100. */
  percent: number;
  /** Orange or red when little room is left. */
  level?: StorageLevel;
}

/** A bar that ends in loose pixels. It has no name: put it in a progress bar, or next to a text that gives its value. */
export function Bar({ percent, level = "normal" }: BarProps): ReactElement {
  return (
    <div className={`border-ink flex h-5 overflow-hidden border-2 bg-white ${COLORS[level]}`}>
      <span className="marked shrink-0 bg-current" style={{ width: `${percent}%` }} />
      <span className="progress-edge w-6 shrink-0 forced-colors:hidden" />
    </div>
  );
}
