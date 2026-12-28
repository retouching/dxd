import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Storages } from "@/components/panel/admin/site/Storages";

export const Route = createFileRoute("/_panel/admin/storages")({
  component: StoragesRoute,
});

function StoragesRoute(): ReactElement {
  return <Storages site={Route.useRouteContext().api.admin.site} />;
}
