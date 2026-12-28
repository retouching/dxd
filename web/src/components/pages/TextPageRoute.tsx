import { notFound } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import type { Api } from "@/api/api";
import { FigurePage } from "@/components/FigurePage";
import { PageMessage } from "@/components/PageMessage";
import { PublicPage } from "@/components/pages/PublicPage";
import { SiteLinks } from "@/components/SiteLinks";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";
import { PAGE_TITLES, type PageName, type TextPage } from "@/pages/types";

interface TextPageRouteProps {
  api: Api;
  name: PageName;
  /** The key of the mascot that the address asks for. */
  mascot: string | undefined;
  /** What the route asked for before the page. */
  text: TextPage | undefined;
}

/** A page that admins write. The ones that are hidden do not exist. */
export function TextPageRoute({ api, name, mascot: key, text }: TextPageRouteProps): ReactElement {
  const [mascot] = useState(() => chooseMascot(key));
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title={PAGE_TITLES[name]} size="text">
          {message}
        </FigurePage>
      )}
    >
      {({ config, account }) => {
        if (!config.pages.includes(name)) {
          throw notFound({ routeId: "__root__" });
        }
        return (
          <PublicPage
            config={config}
            account={account}
            mascot={mascot}
            name={name}
            text={text}
            load={api.page}
          />
        );
      }}
    </WithSite>
  );
}

/** Takes the place of the page when its text needs more time. */
export function WaitingPage({
  api,
  name,
  mascot: key,
}: Omit<TextPageRouteProps, "text">): ReactElement {
  const [mascot] = useState(() => chooseMascot(key));
  const site = api.known();
  return (
    <FigurePage
      mascot={mascot}
      title={PAGE_TITLES[name]}
      size="text"
      footer={site && <SiteLinks config={site.config} loggedIn={site.account !== null} />}
    >
      <PageMessage waited />
    </FigurePage>
  );
}
