import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { beforePage, WAITS } from "@/api/nextPage";
import { TextPageRoute, WaitingPage } from "@/components/pages/TextPageRoute";

interface PageSearch {
  mascot?: string;
}

export const Route = createFileRoute("/faq")({
  ...WAITS,
  validateSearch: ({ mascot }): PageSearch => (typeof mascot === "string" ? { mascot } : {}),
  loader: ({ context: { api }, abortController }) =>
    beforePage(api, () => api.page("faq", abortController.signal)),
  component: FaqRoute,
  pendingComponent: FaqWaits,
});

function FaqRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  return (
    <TextPageRoute
      api={api}
      name="faq"
      mascot={Route.useSearch().mascot}
      text={Route.useLoaderData()}
    />
  );
}

function FaqWaits(): ReactElement {
  const { api } = Route.useRouteContext();
  return <WaitingPage api={api} name="faq" mascot={Route.useSearch().mascot} />;
}
