import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { PageEditor } from "@/components/panel/admin/site/PageEditor";

export const Route = createFileRoute("/_panel/admin/pages_/$name")({
  component: EditorRoute,
});

function EditorRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { name } = Route.useParams();
  return <PageEditor key={name} site={api.admin.site} name={name} />;
}
