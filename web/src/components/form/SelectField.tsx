import type { VNode } from "preact";
import { useId } from "preact/hooks";

interface SelectFieldProps<Value extends string> {
  label: string;
  choices: readonly { value: Value; label: string }[];
  value: Value;
  onChange: (value: Value) => void;
}

/** One choice of a list, with its label. */
export function SelectField<Value extends string>({
  label,
  choices,
  value,
  onChange,
}: SelectFieldProps<Value>): VNode {
  const id = useId();
  return (
    <div className="grid gap-1">
      <label htmlFor={id} className="font-bold">
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={({ currentTarget }) => {
          const chosen = choices.find((choice) => choice.value === currentTarget.value);
          if (chosen) {
            onChange(chosen.value);
          }
        }}
        className="pixel-16 field arrow w-full pl-3"
      >
        {choices.map((choice) => (
          <option key={choice.value} value={choice.value}>
            {choice.label}
          </option>
        ))}
      </select>
    </div>
  );
}
