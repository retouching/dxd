import type { ReactElement } from "react";
import { buttonLook } from "@/components/buttonLook";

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
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={name}
      className={`${buttonLook(main ? "main" : "other")} min-h-8 shrink-0 px-3 pointer-coarse:min-h-11`}
    >
      {label}
    </button>
  );
}
