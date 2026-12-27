import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Albums } from "@/components/panel/albums/Albums";
import { queryOf, readListSearch, searchOf } from "@/library/search";

export const Route = createFileRoute("/_panel/albums/")({
  validateSearch: readListSearch,
  component: AlbumsRoute,
});

function AlbumsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const query = queryOf(Route.useSearch());
  const navigate = Route.useNavigate();
  return (
    <Albums
      library={api.library}
      query={query}
      onQuery={(next) => {
        const typing = next.search !== query.search;
        return navigate({ search: searchOf(next), replace: typing, resetScroll: !typing });
      }}
      onOpen={(album) => navigate({ to: "/albums/$album", params: { album } })}
    />
  );
}
