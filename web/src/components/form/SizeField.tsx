import type { ReactElement } from "react";
import { Field } from "@/components/form/Field";
import { SIZE_UNITS, type TypedSize } from "@/upload/size";

interface SizeFieldProps {
  label: string;
  name: string;
  /** What an empty field means, such as "no limit". */
  empty: string;
  value: TypedSize;
  onChange: (value: TypedSize) => void;
  refusal?: string | undefined;
}

/** A number and its unit, or nothing. */
export function SizeField({
  label,
  name,
  empty,
  value,
  onChange,
  refusal,
}: SizeFieldProps): ReactElement {
  return (
    <Field
      label={label}
      name={name}
      inputMode="decimal"
      optional
      hint={`Empty: ${empty}`}
      value={value.amount}
      onChange={(amount) => onChange({ ...value, amount })}
      refusal={refusal}
    >
      <select
        aria-label={`Unit of: ${label}`}
        value={value.unit}
        onChange={({ target }) => {
          const unit = SIZE_UNITS.find((known) => known === target.value);
          if (unit) {
            onChange({ ...value, unit });
          }
        }}
        className="pixel-16 field arrow shrink-0 pl-3"
      >
        {SIZE_UNITS.map((unit) => (
          <option key={unit}>{unit}</option>
        ))}
      </select>
    </Field>
  );
}
