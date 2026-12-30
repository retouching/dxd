import type { VNode } from "preact";
import { useEffect } from "preact/hooks";
import { useSite } from "@/api/useSite";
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
export function Page(props: PageProps): VNode | null {
  const name = NAMES[props.place.path];
  return name ? <Text key={name} name={name} {...props} /> : null;
}

function Text({ name, api, place, text }: PageProps & { name: PageName }): VNode {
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
      {({ config, account }, logOut) =>
        config.pages.includes(name) ? (
          <PublicPage
            config={config}
            account={account}
            logOut={logOut}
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
export function Waits(props: PageProps): VNode | null {
  const name = NAMES[props.place.path];
  return name ? <WaitingText key={name} name={name} {...props} /> : null;
}

function WaitingText({ name, api, place }: PageProps & { name: PageName }): VNode {
  const mascot = useMascot(place);
  const { state, logOut } = useSite(api, false);
  return (
    <FigurePage
      mascot={mascot}
      title={PAGE_TITLES[name]}
      size="text"
      footer={
        state.status === "ready" && (
          <SiteLinks
            config={state.site.config}
            loggedIn={state.site.account !== null}
            logOut={logOut}
          />
        )
      }
    >
      <PageMessage waited />
    </FigurePage>
  );
}
