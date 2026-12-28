import { notFound } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import type { Api } from "@/api/api";
import { FigurePage } from "@/components/FigurePage";
import { PublicPage } from "@/components/pages/PublicPage";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";
import { PAGE_TITLES, type PageName } from "@/pages/types";

interface TextPageRouteProps {
  api: Api;
  name: PageName;
  /** The key of the mascot that the address asks for. */
  mascot: string | undefined;
}

/** A page that admins write. The ones that are hidden do not exist. */
export function TextPageRoute({ api, name, mascot: key }: TextPageRouteProps): ReactElement {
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
            load={api.page}
          />
        );
      }}
    </WithSite>
  );
}
