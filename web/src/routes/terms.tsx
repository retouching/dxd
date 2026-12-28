import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { beforePage, WAITS } from "@/api/nextPage";
import { TextPageRoute, WaitingPage } from "@/components/pages/TextPageRoute";

interface PageSearch {
  mascot?: string;
}

export const Route = createFileRoute("/terms")({
  ...WAITS,
  validateSearch: ({ mascot }): PageSearch => (typeof mascot === "string" ? { mascot } : {}),
  loader: ({ context: { api }, abortController }) =>
    beforePage(api, () => api.page("terms", abortController.signal)),
  component: TermsRoute,
  pendingComponent: TermsWaits,
});

function TermsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  return (
    <TextPageRoute
      api={api}
      name="terms"
      mascot={Route.useSearch().mascot}
      text={Route.useLoaderData()}
    />
  );
}

function TermsWaits(): ReactElement {
  const { api } = Route.useRouteContext();
  return <WaitingPage api={api} name="terms" mascot={Route.useSearch().mascot} />;
}
