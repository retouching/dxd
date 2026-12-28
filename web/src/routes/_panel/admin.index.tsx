import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Overview } from "@/components/panel/admin/site/Overview";

export const Route = createFileRoute("/_panel/admin/")({
  component: OverviewRoute,
});

function OverviewRoute(): ReactElement {
  return <Overview site={Route.useRouteContext().api.admin.site} />;
}
