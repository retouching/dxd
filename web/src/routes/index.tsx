import { createFileRoute } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { Home } from "@/components/Home";
import { Page } from "@/components/Page";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";

interface HomeSearch {
  mascot?: string;
}

export const Route = createFileRoute("/")({
  validateSearch: ({ mascot }): HomeSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: HomeRoute,
});

function HomeRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { mascot: key } = Route.useSearch();
  const [mascot] = useState(() => chooseMascot(key));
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
