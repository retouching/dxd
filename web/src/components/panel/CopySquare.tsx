import type { ReactElement } from "react";
import { Icon } from "@/components/Icon";
import { SQUARE } from "@/components/panel/look";
import { useCopy } from "@/components/useCopy";

const RESULTS = {
  copied: { icon: "tick", text: "Link copied" },
  refused: { icon: "cross", text: "The browser did not copy the link" },
} as const;

interface CopySquareProps {
  /** What has this link. */
  name: string;
  url: string;
}

export function CopySquare({ name, url }: CopySquareProps): ReactElement {
  const { result, copy } = useCopy(url);
  return (
    <>
      <button
        type="button"
        aria-label={`Copy the link of ${name}`}
        title={result ? RESULTS[result].text : "Copy the link"}
        onClick={copy}
        className={
          result === "copied" ? `${SQUARE} bg-accent-ink! text-paper! marked shadow-none!` : SQUARE
        }
      >
        <Icon name={result ? RESULTS[result].icon : "copy"} />
      </button>
      <span role="status" className="sr-only">
        {result && RESULTS[result].text}
      </span>
    </>
  );
}
