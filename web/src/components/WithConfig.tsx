import type { ReactElement } from "react";
import type { Api } from "@/api/api";
import { useConfig } from "@/api/useConfig";
import { Page } from "@/components/Page";
import { SmallButton } from "@/components/SmallButton";
import type { Mascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";

interface WithConfigProps {
  api: Api;
  mascot: Mascot;
  /** What the page is about, for a screen reader. */
  label: string;
  /** The page, once the settings are known. */
  children: (config: SiteConfig) => ReactElement;
}

/** Shows the mascot at once, then the page when the server has sent the settings of the site. */
export function WithConfig({ api, mascot, label, children }: WithConfigProps): ReactElement {
  const { state, retry } = useConfig(api);
  if (state.status === "ready") {
    return children(state.config);
  }
  return (
    <Page mascot={mascot} busy={state.status === "loading"} label={label}>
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
      </div>
    </Page>
  );
}
