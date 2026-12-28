import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Pages } from "@/components/panel/admin/site/Pages";

export const Route = createFileRoute("/_panel/admin/pages")({
  component: PagesRoute,
});

function PagesRoute(): ReactElement {
  return <Pages site={Route.useRouteContext().api.admin.site} />;
}
