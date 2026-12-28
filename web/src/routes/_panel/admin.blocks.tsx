import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Blocks } from "@/components/panel/admin/access/Blocks";
import { readListSearch } from "@/library/search";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/admin/blocks")({
  validateSearch: readListSearch,
  component: BlocksRoute,
});

function BlocksRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const controls = useListQuery({ to: "/admin/blocks" }, Route.useSearch());
  const opened = useMatch({
    from: "/_panel/admin/blocks/$action/{-$item}",
    shouldThrow: false,
  });
  return <Blocks access={api.admin.access} opened={opened?.params} {...controls} />;
}
