import type { ReactElement } from "react";

interface CheckProps {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

/** A box with its label. */
export function Check({ label, checked, onChange }: CheckProps): ReactElement {
  return (
    <label className="flex items-center gap-2 py-1 pointer-coarse:min-h-10">
      <input
        type="checkbox"
        checked={checked}
        onChange={({ target }) => onChange(target.checked)}
        className="box"
      />
      {label}
    </label>
  );
}
