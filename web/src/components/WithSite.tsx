import type { ReactElement, ReactNode } from "react";
import type { Api, Site } from "@/api/api";
import { useSite } from "@/api/useSite";
import { PageMessage } from "@/components/PageMessage";

interface WithSiteProps {
  api: Api;
  /** The page cannot start with what the last one learned. */
  fresh?: boolean;
  /** What the route of the page asked for before it. */
  answer?: Site | undefined;
  /** The page around the message, while there is nothing else to show. */
  frame: (message: ReactNode, loading: boolean) => ReactElement;
  /** The page, once the server has answered. */
  children: (site: Site) => ReactElement;
}

/** Shows the mascot at once, then the page when the server has sent what it needs. */
export function WithSite({
  api,
  fresh = false,
  answer,
  frame,
  children,
}: WithSiteProps): ReactElement {
  const { state, retry } = useSite(api, fresh, answer);
  if (state.status === "ready") {
    return children(state.site);
  }
  return frame(
    <PageMessage reason={state.status === "failed" ? state.reason : undefined} onRetry={retry} />,
    state.status === "loading",
  );
}
