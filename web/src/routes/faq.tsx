import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { TextPageRoute } from "@/components/pages/TextPageRoute";

interface PageSearch {
  mascot?: string;
}

export const Route = createFileRoute("/faq")({
  validateSearch: ({ mascot }): PageSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: FaqRoute,
});

function FaqRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  return <TextPageRoute api={api} name="faq" mascot={Route.useSearch().mascot} />;
}
