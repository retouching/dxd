import type { ReactElement, ReactNode } from "react";
import type { Api, Site } from "@/api/api";
import { useSite } from "@/api/useSite";
import { SmallButton } from "@/components/SmallButton";

interface WithSiteProps {
  api: Api;
  /** The page cannot start with what the last one learned. */
  fresh?: boolean;
  /** The page around the message, while there is nothing else to show. */
  frame: (message: ReactNode, loading: boolean) => ReactElement;
  /** The page, once the server has answered. */
  children: (site: Site) => ReactElement;
}

/** Shows the mascot at once, then the page when the server has sent what it needs. */
export function WithSite({ api, fresh = false, frame, children }: WithSiteProps): ReactElement {
  const { state, retry } = useSite(api, fresh);
  if (state.status === "ready") {
    return children(state.site);
  }
  return frame(
    <div className="grid min-h-36 place-content-center justify-items-center gap-3 text-center">
      {state.status === "loading" ? (
        <p role="status">Loading…</p>
      ) : (
        <>
          <p role="alert" className="text-alert font-bold">
            {state.reason}
          </p>
          <SmallButton main label="Try again" onClick={retry} />
        </>
      )}
    </div>,
    state.status === "loading",
  );
}
