import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Settings } from "@/components/panel/admin/site/Settings";

export const Route = createFileRoute("/_panel/admin/settings")({
  component: SettingsRoute,
});

function SettingsRoute(): ReactElement {
  return <Settings site={Route.useRouteContext().api.admin.site} />;
}
