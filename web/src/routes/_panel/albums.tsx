import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Albums } from "@/components/panel/albums/Albums";
import { queryOf, readListSearch, searchOf } from "@/library/search";

export const Route = createFileRoute("/_panel/albums")({
  validateSearch: readListSearch,
  component: AlbumsRoute,
});

function AlbumsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const query = queryOf(Route.useSearch());
  const navigate = Route.useNavigate();
  const opened = useMatch({ from: "/_panel/albums/$action/{-$item}", shouldThrow: false });
  return (
    <Albums
      library={api.library}
      opened={opened?.params}
      query={query}
      onQuery={(next) => {
        const typing = next.search !== query.search;
        return navigate({ search: searchOf(next), replace: typing, resetScroll: !typing });
      }}
    />
  );
}
