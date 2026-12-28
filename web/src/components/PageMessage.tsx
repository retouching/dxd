import type { ReactElement } from "react";
import { SmallButton } from "@/components/SmallButton";

interface PageMessageProps {
  /** Why the content of the page is missing. The page still waits for it without one. */
  reason?: string | undefined;
  onRetry: () => void;
}

/** What a page shows in place of its content. It has one height, so the page moves only once. */
export function PageMessage({ reason, onRetry }: PageMessageProps): ReactElement {
  return (
    <div className="grid min-h-36 place-content-center justify-items-center gap-3 text-center">
      {reason === undefined ? (
        <p role="status">Loading…</p>
      ) : (
        <>
          <p role="alert" className="text-alert font-bold">
            {reason}
          </p>
          <SmallButton main label="Try again" onClick={onRetry} />
        </>
      )}
    </div>
  );
}
