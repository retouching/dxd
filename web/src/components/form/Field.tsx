import type { ComponentChildren, Ref, VNode } from "preact";
import { useId } from "preact/hooks";

interface FieldProps {
  label: string;
  name: string;
  type?: "text" | "password";
  autoComplete?: string;
  inputMode?: "text" | "numeric" | "decimal";
  value: string;
  onChange: (value: string) => void;
  /** What to type, above the field. */
  hint?: string;
  /** The field can stay empty. */
  optional?: boolean;
  /** Why the server refused the value. */
  refusal?: string | undefined;
  field?: Ref<HTMLInputElement>;
  /** What goes at the right of the field, such as a unit. */
  children?: ComponentChildren;
}

/** A text with its label. */
export function Field({
  label,
  type,
  value,
  onChange,
  hint,
  optional = false,
  refusal,
  field,
  children,
  ...input
}: FieldProps): VNode {
  const id = useId();
  const [hintId, refusalId] = [`${id}-hint`, `${id}-refusal`];
  return (
    <div className="grid gap-1">
      <div className="flex flex-wrap justify-between gap-x-3">
        <label htmlFor={id} className="font-bold">
          {label}
        </label>
        {hint && <p id={hintId}>{hint}</p>}
      </div>
      <div className="flex gap-2">
        <input
          {...input}
          {...(type === "password" ? { type } : {})}
          ref={field ?? null}
          id={id}
          required={!optional}
          autoCapitalize="none"
          spellcheck={false}
          value={value}
          onInput={(event) => onChange(event.currentTarget.value)}
          aria-invalid={refusal !== undefined}
          aria-describedby={[hint && hintId, refusal && refusalId].filter(Boolean).join(" ")}
          className="pixel-16 field w-full min-w-0 px-3"
        />
        {children}
      </div>
      <p id={refusalId} role="alert" className="text-alert font-bold empty:hidden">
        {refusal}
      </p>
    </div>
  );
}
