import type { VNode } from "preact";
import { useCallback } from "preact/hooks";
import type { Account } from "@/account/types";
import { FigurePage } from "@/components/FigurePage";
import { PageMessage } from "@/components/PageMessage";
import { FormattedText } from "@/components/pages/FormattedText";
import { SiteLinks } from "@/components/SiteLinks";
import { useLoad } from "@/library/useLoad";
import type { Mascot } from "@/mascots";
import { type LoadPage, PAGE_TITLES, type PageName, type TextPage } from "@/pages/types";
import { formatDate } from "@/upload/format";
import type { SiteConfig } from "@/upload/types";

interface PublicPageProps {
  config: SiteConfig;
  account: Account | null;
  /** Closes the session and shows the page without the account. */
  logOut: () => Promise<void>;
  mascot: Mascot;
  name: PageName;
  /** What the route of the page asked for before it. */
  text: TextPage | undefined;
  load: LoadPage;
}

/** A page that an admin wrote, such as the FAQ. */
export function PublicPage({
  config,
  account,
  logOut,
  mascot,
  name,
  text,
  load,
}: PublicPageProps): VNode {
  const { state, reload } = useLoad(
    useCallback(
      (signal: AbortSignal) => (text ? Promise.resolve(text) : load(name, signal)),
      [load, name, text],
    ),
    text,
  );
  return (
    <FigurePage
      mascot={mascot}
      title={PAGE_TITLES[name]}
      size="text"
      foot={state.status === "ready" && `Last changed on ${formatDate(state.value.updated_at)}`}
      footer={<SiteLinks config={config} loggedIn={account !== null} logOut={logOut} />}
    >
      {state.status === "ready" ? (
        <div className="mt-3">
          <FormattedText text={state.value.content} />
        </div>
      ) : (
        <PageMessage
          reason={state.status === "failed" ? state.reason : undefined}
          onRetry={reload}
        />
      )}
    </FigurePage>
  );
}
