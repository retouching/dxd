import type { ReactElement } from "react";
import { Loading } from "@/components/Loading";
import { SmallButton } from "@/components/SmallButton";

interface PageMessageProps {
  /** Why the content of the page is missing. The page still waits for it without one. */
  reason?: string | undefined;
  /** The page before this one already waited. */
  waited?: boolean;
  onRetry?: () => void;
}

/** What a page shows in place of its content. */
export function PageMessage({ reason, waited = false, onRetry }: PageMessageProps): ReactElement {
  return (
    <div className="grid min-h-36 grow place-content-center justify-items-center gap-3 text-center">
      {reason === undefined ? (
        <Loading waited={waited} />
      ) : (
        <>
          <p role="alert" className="text-alert font-bold">
            {reason}
          </p>
          {onRetry && <SmallButton main label="Try again" onClick={onRetry} />}
        </>
      )}
    </div>
  );
}
