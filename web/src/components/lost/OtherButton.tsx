import type { ReactElement } from "react";

interface OtherButtonProps {
  label: string;
  onClick: () => void;
}

/** The second choice of a window, under the link to the home page. */
export function OtherButton({ label, onClick }: OtherButtonProps): ReactElement {
  return (
    <button
      type="button"
      onClick={onClick}
      className="bevel border-ink bg-tile hover:bg-accent-light grid min-h-11 grid-cols-1 place-items-center border-2 px-4 py-2 font-bold [--bevel-dark:var(--color-tile-dark)] [--bevel-light:var(--color-paper)]"
    >
      <span className="w-even">{label}</span>
    </button>
  );
}
