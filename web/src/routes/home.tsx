import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { Home } from "@/components/Home";
import { Page } from "@/components/Page";
import { WithSite } from "@/components/WithSite";
import { flushSync } from "@/library/flushSync";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

function HomeRoute({ api, place }: PageProps): VNode {
  const mascot = useMascot(place);
  const [logouts, setLogouts] = useState(0);
  return (
    <WithSite
      api={api}
      frame={(message, loading) => (
        <Page mascot={mascot} home busy={loading} label="Upload">
          {message}
        </Page>
      )}
    >
      {({ config, account }, logOut) => (
        <Home
          key={logouts} // the files and the options of the account leave with it
          config={config}
          account={account}
          logOut={async () => {
            await logOut();
            flushSync(() => setLogouts(logouts + 1));
          }}
          mascot={mascot}
          send={account ? api.sendWithAccount : api.send}
          solveCaptcha={api.solveCaptcha}
        />
      )}
    </WithSite>
  );
}

export { HomeRoute as Page };
