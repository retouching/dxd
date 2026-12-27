import type { ReactElement } from "react";
import { buttonLook } from "@/components/buttonLook";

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
      className={`${buttonLook("other")} grid min-h-11 grid-cols-1 place-items-center px-4 py-2`}
    >
      <span className="w-even">{label}</span>
    </button>
  );
}
