import type { ReactElement } from "react";
import { Home } from "@/components/Home";
import { Page } from "@/components/Page";
import { WithSite } from "@/components/WithSite";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

function HomeRoute({ api, place }: PageProps): ReactElement {
  const mascot = useMascot(place);
  return (
    <WithSite
      api={api}
      frame={(message, loading) => (
        <Page mascot={mascot} home busy={loading} label="Upload">
          {message}
        </Page>
      )}
    >
      {({ config, account }) => (
        <Home
          config={config}
          account={account}
          mascot={mascot}
          send={account ? api.sendWithAccount : api.send}
          solveCaptcha={api.solveCaptcha}
        />
      )}
    </WithSite>
  );
}

export { HomeRoute as Page };
