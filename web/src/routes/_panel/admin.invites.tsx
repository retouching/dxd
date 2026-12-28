import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Invites } from "@/components/panel/admin/access/Invites";
import { readListSearch } from "@/library/search";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/admin/invites")({
  validateSearch: readListSearch,
  component: InvitesRoute,
});

function InvitesRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const controls = useListQuery({ to: "/admin/invites" }, Route.useSearch());
  const opened = useMatch({
    from: "/_panel/admin/invites/$action/{-$item}",
    shouldThrow: false,
  });
  return <Invites access={api.admin.access} opened={opened?.params} {...controls} />;
}
