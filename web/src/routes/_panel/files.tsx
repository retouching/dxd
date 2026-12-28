import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Files } from "@/components/panel/files/Files";
import { readListSearch } from "@/library/search";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/files")({
  validateSearch: readListSearch,
  component: FilesRoute,
});

function FilesRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const controls = useListQuery({ to: "/files" }, Route.useSearch());
  const opened = useMatch({ from: "/_panel/files/$action/{-$item}", shouldThrow: false });
  return <Files library={api.library} opened={opened?.params} {...controls} />;
}
