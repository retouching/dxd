import type { VNode } from "preact";
import { useId } from "preact/hooks";

interface SwitchProps<Value extends string | boolean> {
  label: string;
  choices: readonly { value: Value; label: string }[];
  value: Value;
  onChange: (value: Value) => void;
  className: string;
}

/** A few choices side by side in one field. All of them are visible. */
export function Switch<Value extends string | boolean>({
  label,
  choices,
  value,
  onChange,
  className,
}: SwitchProps<Value>): VNode {
  const id = useId();
  return (
    <div role="radiogroup" aria-labelledby={id} className={className}>
      <span id={id} className="font-bold">
        {label}
      </span>
      <div className="field divide-ink grid w-full shrink-0 auto-cols-fr grid-flow-col divide-x-2 min-[360px]:max-[520px]:w-40">
        {choices.map((choice) => (
          <label
            key={choice.label}
            className="pixel-16 has-checked:marked hover:bg-tile has-checked:bg-accent-ink has-checked:text-paper grid grid-cols-1 place-items-center"
          >
            <input
              type="radio"
              name={id}
              checked={choice.value === value}
              onChange={() => onChange(choice.value)}
              className="sr-only"
            />
            <span className="w-even">{choice.label}</span>
          </label>
        ))}
      </div>
    </div>
  );
}
