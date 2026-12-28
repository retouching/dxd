import type { ReactElement } from "react";

interface LoadingProps {
  /** The page before this one already waited, so the message shows at once. */
  waited?: boolean;
}

/** Says that the server has not answered yet, after 300 milliseconds: most answers come before. */
export function Loading({ waited = false }: LoadingProps): ReactElement {
  return (
    <p role="status" className={waited ? "" : "late"}>
      Loading…
    </p>
  );
}
