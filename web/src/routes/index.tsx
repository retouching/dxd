import { createFileRoute } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { Home } from "@/components/Home";
import { WithConfig } from "@/components/WithConfig";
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
    <WithConfig api={api} mascot={mascot} label="Upload">
      {(config) => (
        <Home config={config} mascot={mascot} send={api.send} solveCaptcha={api.solveCaptcha} />
      )}
    </WithConfig>
  );
}
