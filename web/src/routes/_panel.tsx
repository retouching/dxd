import { createFileRoute, Outlet } from "@tanstack/react-router";
import { type ReactElement, type ReactNode, useState } from "react";
import { beforePage, WAITS } from "@/api/nextPage";
import { PageMessage } from "@/components/PageMessage";
import { Panel } from "@/components/panel/Panel";
import { PanelFrame } from "@/components/panel/PanelFrame";
import { SiteBar } from "@/components/panel/SiteBar";
import { ToLogin } from "@/components/panel/ToLogin";
import { useToLogin } from "@/components/panel/useToLogin";
import { WithSite } from "@/components/WithSite";
import { chooseMascot, type Mascot } from "@/mascots";

interface PanelSearch {
  mascot?: string;
}

export const Route = createFileRoute("/_panel")({
  ...WAITS,
  validateSearch: ({ mascot }): PanelSearch => (typeof mascot === "string" ? { mascot } : {}),
  loader: ({ context: { api } }) =>
    beforePage(api, async () => {
      const [config, account] = await Promise.all([api.config(), api.account()]);
      return { config, account };
    }),
  component: PanelRoute,
  pendingComponent: PanelWaits,
});

/** Every page for people who are logged in. The others go to the login page. */
function PanelRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { mascot: key } = Route.useSearch();
  const navigate = Route.useNavigate();
  const [mascot] = useState(() => chooseMascot(key));
  const toLogin = useToLogin();
  return (
    <WithSite
      api={api}
      fresh
      answer={Route.useLoaderData()}
      frame={(message) => <Frame mascot={mascot}>{message}</Frame>}
    >
      {({ config, account }) =>
        account ? (
          <Panel
            config={config}
            account={account}
            mascot={mascot}
            loadAccount={api.account}
            loadConfig={api.config}
            loadCounts={api.counts}
            settings={api.settings}
            logOut={api.logOut}
            onLoggedOut={() => navigate({ to: "/login" })}
            onSessionOver={toLogin}
          >
            <Outlet />
          </Panel>
        ) : (
          <Frame mascot={mascot}>
            <ToLogin />
          </Frame>
        )
      }
    </WithSite>
  );
}

/** Takes the place of the panel when the account needs more time. */
function PanelWaits(): ReactElement {
  const { mascot: key } = Route.useSearch();
  const [mascot] = useState(() => chooseMascot(key));
  return (
    <Frame mascot={mascot}>
      <PageMessage waited />
    </Frame>
  );
}

/** The panel before it knows who is here. */
function Frame({ mascot, children }: { mascot: Mascot; children: ReactNode }): ReactElement {
  return (
    <PanelFrame mascot={mascot} menu={<SiteBar />}>
      {children}
    </PanelFrame>
  );
}
