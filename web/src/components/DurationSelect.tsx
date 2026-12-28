import type { VNode } from "preact";
import { durations, formatDuration } from "@/upload/format";
import type { Limits } from "@/upload/types";

const FOREVER = "forever";

interface DurationSelectProps {
  id: string;
  limits: Pick<Limits, "min_duration" | "max_duration" | "permanent">;
  /** `null` keeps a file without an end date. */
  value: number | null;
  onChange: (duration: number | null) => void;
  className?: string;
}

/** The durations that the limits allow for a file. */
export function DurationSelect({
  id,
  limits,
  value,
  onChange,
  className = "",
}: DurationSelectProps): VNode {
  return (
    <select
      id={id}
      value={String(value ?? FOREVER)}
      onChange={({ currentTarget }) =>
        onChange(currentTarget.value === FOREVER ? null : Number(currentTarget.value))
      }
      className={`pixel-16 field arrow w-full pl-3 ${className}`}
    >
      {durations(limits.min_duration, limits.max_duration).map((duration) => (
        <option key={duration} value={duration}>
          {formatDuration(duration)}
        </option>
      ))}
      {limits.permanent && <option value={FOREVER}>Permanent</option>}
    </select>
  );
}
