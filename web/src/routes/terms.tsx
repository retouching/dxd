import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { TextPageRoute } from "@/components/pages/TextPageRoute";

interface PageSearch {
  mascot?: string;
}

export const Route = createFileRoute("/terms")({
  validateSearch: ({ mascot }): PageSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: TermsRoute,
});

function TermsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  return <TextPageRoute api={api} name="terms" mascot={Route.useSearch().mascot} />;
}
