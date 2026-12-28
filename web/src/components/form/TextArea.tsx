import type { ComponentChildren, VNode } from "preact";
import { useId } from "preact/hooks";

interface TextAreaProps {
  label: string;
  name: string;
  value: string;
  onChange: (value: string) => void;
  /** What to type, above the field. */
  hint: ComponentChildren;
  /** The lines that it shows when it is empty. It grows with its text. */
  rows: number;
  /** Whether the text is prose, with words to check. */
  prose?: boolean;
  refusal?: string | undefined;
}

/** A text of several lines with its label. */
export function TextArea({
  label,
  name,
  value,
  onChange,
  hint,
  rows,
  prose = false,
  refusal,
}: TextAreaProps): VNode {
  const id = useId();
  const [hintId, refusalId] = [`${id}-hint`, `${id}-refusal`];
  return (
    <div className="grid gap-1">
      <label htmlFor={id} className="font-bold">
        {label}
      </label>
      <p id={hintId} className="text-pretty">
        {hint}
      </p>
      <textarea
        id={id}
        name={name}
        rows={rows}
        style={{ minHeight: `calc(${rows} * 1.5rem + 1.25rem)` }}
        value={value}
        onInput={(event) => onChange(event.currentTarget.value)}
        spellcheck={prose}
        autoCapitalize={prose ? "sentences" : "none"}
        aria-invalid={refusal !== undefined}
        aria-describedby={[hintId, refusal && refusalId].filter(Boolean).join(" ")}
        className="pixel-16 field field-sizing-content h-auto! resize-y px-3 py-2"
      />
      <p id={refusalId} role="alert" className="text-alert font-bold empty:hidden">
        {refusal}
      </p>
    </div>
  );
}
