import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { TextPageRoute } from "@/components/pages/TextPageRoute";

interface PageSearch {
  mascot?: string;
}

export const Route = createFileRoute("/privacy")({
  validateSearch: ({ mascot }): PageSearch => (typeof mascot === "string" ? { mascot } : {}),
  component: PrivacyRoute,
});

function PrivacyRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  return <TextPageRoute api={api} name="privacy" mascot={Route.useSearch().mascot} />;
}
