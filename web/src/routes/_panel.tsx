import { createFileRoute, Outlet } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { Panel } from "@/components/panel/Panel";
import { PanelFrame } from "@/components/panel/PanelFrame";
import { ToLogin } from "@/components/panel/ToLogin";
import { useToLogin } from "@/components/panel/useToLogin";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";

interface PanelSearch {
  mascot?: string;
}

export const Route = createFileRoute("/_panel")({
  validateSearch: ({ mascot }): PanelSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: PanelRoute,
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
      frame={(message) => (
        <PanelFrame
          mascot={mascot}
          menu={
            <p translate="no" className="site-name py-2.5 pl-3 min-[960px]:py-3 min-[960px]:pl-4">
              dxd.moe
            </p>
          }
        >
          {message}
        </PanelFrame>
      )}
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
          <ToLogin />
        )
      }
    </WithSite>
  );
}
