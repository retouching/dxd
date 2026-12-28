import type { VNode } from "preact";
import { useId } from "preact/hooks";
import { DurationSelect } from "@/components/DurationSelect";

/** Every duration, without a maximum. */
const FREE = { min_duration: 86_400, max_duration: null, permanent: true };

interface DurationFieldProps {
  /** In seconds. `null` never ends. */
  value: number | null;
  onChange: (duration: number | null) => void;
}

/** How long somebody cannot do something. */
export function DurationField({ value, onChange }: DurationFieldProps): VNode {
  const id = useId();
  return (
    <div className="grid gap-1">
      <label htmlFor={id} className="font-bold">
        For how long
      </label>
      <DurationSelect id={id} limits={FREE} value={value} onChange={onChange} />
    </div>
  );
}
