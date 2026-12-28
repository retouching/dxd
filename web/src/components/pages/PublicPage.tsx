import { type ReactElement, useCallback } from "react";
import type { Account } from "@/account/types";
import { FigurePage } from "@/components/FigurePage";
import { FormattedText } from "@/components/pages/FormattedText";
import { SiteLinks } from "@/components/SiteLinks";
import { SmallButton } from "@/components/SmallButton";
import { useLoad } from "@/library/useLoad";
import type { Mascot } from "@/mascots";
import { type LoadPage, PAGE_TITLES, type PageName } from "@/pages/types";
import { formatDate } from "@/upload/format";
import type { SiteConfig } from "@/upload/types";

interface PublicPageProps {
  config: SiteConfig;
  account: Account | null;
  mascot: Mascot;
  name: PageName;
  load: LoadPage;
}

/** A page that an admin wrote, such as the FAQ. */
export function PublicPage({ config, account, mascot, name, load }: PublicPageProps): ReactElement {
  const { state, reload } = useLoad(
    useCallback((signal: AbortSignal) => load(name, signal), [load, name]),
  );
  return (
    <FigurePage
      mascot={mascot}
      title={PAGE_TITLES[name]}
      size="text"
      footer={<SiteLinks config={config} loggedIn={account !== null} />}
    >
      {state.status === "ready" && (
        <div className="mt-3 grid gap-5">
          <FormattedText text={state.value.content} />
          <p className="border-ink border-t-2 border-dotted pt-3">
            Last changed on {formatDate(state.value.updated_at)}
          </p>
        </div>
      )}
      {state.status === "loading" && <p role="status">Loading…</p>}
      {state.status === "failed" && (
        <div className="grid min-h-36 place-content-center justify-items-center gap-3 text-center">
          <p role="alert" className="text-alert font-bold">
            {state.reason}
          </p>
          <SmallButton main label="Try again" onClick={reload} />
        </div>
      )}
    </FigurePage>
  );
}
