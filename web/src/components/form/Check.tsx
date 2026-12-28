import type { VNode } from "preact";

interface CheckProps {
  label: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}

/** A box with its label. */
export function Check({ label, checked, onChange }: CheckProps): VNode {
  return (
    <label className="flex items-center gap-2 py-1 pointer-coarse:min-h-10">
      <input
        type="checkbox"
        checked={checked}
        onChange={({ currentTarget }) => onChange(currentTarget.checked)}
        className="box"
      />
      {label}
    </label>
  );
}
