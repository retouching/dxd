import type { ReactElement } from "react";

interface SmallButtonProps {
  label: string;
  /** What a screen reader says, when the label is not enough. */
  name?: string | undefined;
  /** The action that people most likely want. It has the color of the mascot. */
  main?: boolean;
  onClick: () => void;
}

export function SmallButton({
  label,
  name,
  main = false,
  onClick,
}: SmallButtonProps): ReactElement {
  const colors = main
    ? "bg-accent text-on-accent hover:bg-accent-dark hover:text-paper"
    : "bg-tile hover:bg-accent-light [--bevel-dark:var(--color-tile-dark)] [--bevel-light:var(--color-paper)]";
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={name}
      className={`border-ink bevel min-h-8 shrink-0 border-2 px-3 font-bold pointer-coarse:min-h-11 ${colors}`}
    >
      {label}
    </button>
  );
}
