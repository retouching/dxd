import type { ReactElement, ReactNode } from "react";
import { PageMessage } from "@/components/PageMessage";
import { AdminOnly } from "@/components/panel/admin/AdminOnly";
import { Panel } from "@/components/panel/Panel";
import { PanelFrame } from "@/components/panel/PanelFrame";
import { SiteBar } from "@/components/panel/SiteBar";
import { ToLogin } from "@/components/panel/ToLogin";
import { useToLogin } from "@/components/panel/useToLogin";
import { WithSite } from "@/components/WithSite";
import type { Mascot } from "@/mascots";
import { useRouter } from "@/router/routerContext";
import type { PanelProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

/** What is around every page for people who are logged in. The others go to the login page. */
function PanelRoute({ api, place, site, children }: PanelProps): ReactElement {
  const { go } = useRouter();
  const mascot = useMascot(place);
  const toLogin = useToLogin();
  const forAdmins = /^\/admin(?:\/|$)/.test(place.path);
  return (
    <WithSite
      api={api}
      fresh
      answer={site}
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
            onLoggedOut={() => go("/login")}
            onSessionOver={toLogin}
          >
            {forAdmins ? <AdminOnly>{children}</AdminOnly> : children}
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
export function Waits({ place }: Pick<PanelProps, "place">): ReactElement {
  const mascot = useMascot(place);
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

export { PanelRoute as Panel };
