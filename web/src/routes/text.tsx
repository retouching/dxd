import { type ReactElement, useEffect } from "react";
import { FigurePage } from "@/components/FigurePage";
import { PageMessage } from "@/components/PageMessage";
import { PublicPage } from "@/components/pages/PublicPage";
import { SiteLinks } from "@/components/SiteLinks";
import { WithSite } from "@/components/WithSite";
import { PAGE_TITLES, type PageName } from "@/pages/types";
import { useRouter } from "@/router/routerContext";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

const NAMES: Readonly<Record<string, PageName>> = {
  "/faq": "faq",
  "/privacy": "privacy",
  "/terms": "terms",
};

/** A page that admins write. The ones that are hidden do not exist. */
export function Page(props: PageProps): ReactElement | null {
  const name = NAMES[props.place.path];
  return name ? <Text key={name} name={name} {...props} /> : null;
}

function Text({ name, api, place, text }: PageProps & { name: PageName }): ReactElement {
  const mascot = useMascot(place);
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title={PAGE_TITLES[name]} size="text">
          {message}
        </FigurePage>
      )}
    >
      {({ config, account }) =>
        config.pages.includes(name) ? (
          <PublicPage
            config={config}
            account={account}
            mascot={mascot}
            name={name}
            text={text}
            load={api.page}
          />
        ) : (
          <Missing />
        )
      }
    </WithSite>
  );
}

/** Leaves its place to the page of an address that does not exist. */
function Missing(): null {
  const { miss } = useRouter();
  useEffect(() => {
    miss().catch(() => undefined);
  }, [miss]);
  return null;
}

/** Takes the place of the page when its text needs more time. */
export function Waits(props: PageProps): ReactElement | null {
  const name = NAMES[props.place.path];
  return name ? <WaitingText key={name} name={name} {...props} /> : null;
}

function WaitingText({ name, api, place }: PageProps & { name: PageName }): ReactElement {
  const mascot = useMascot(place);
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
