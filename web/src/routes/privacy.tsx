import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { beforePage, WAITS } from "@/api/nextPage";
import { TextPageRoute, WaitingPage } from "@/components/pages/TextPageRoute";

interface PageSearch {
  mascot?: string;
}

export const Route = createFileRoute("/privacy")({
  ...WAITS,
  validateSearch: ({ mascot }): PageSearch => (typeof mascot === "string" ? { mascot } : {}),
  loader: ({ context: { api }, abortController }) =>
    beforePage(api, () => api.page("privacy", abortController.signal)),
  component: PrivacyRoute,
  pendingComponent: PrivacyWaits,
});

function PrivacyRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  return (
    <TextPageRoute
      api={api}
      name="privacy"
      mascot={Route.useSearch().mascot}
      text={Route.useLoaderData()}
    />
  );
}

function PrivacyWaits(): ReactElement {
  const { api } = Route.useRouteContext();
  return <WaitingPage api={api} name="privacy" mascot={Route.useSearch().mascot} />;
}
