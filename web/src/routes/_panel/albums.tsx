import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Albums } from "@/components/panel/albums/Albums";
import { readListSearch } from "@/library/search";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/albums")({
  validateSearch: readListSearch,
  component: AlbumsRoute,
});

function AlbumsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const controls = useListQuery({ to: "/albums" }, Route.useSearch());
  const opened = useMatch({ from: "/_panel/albums/$action/{-$item}", shouldThrow: false });
  return <Albums library={api.library} opened={opened?.params} {...controls} />;
}
