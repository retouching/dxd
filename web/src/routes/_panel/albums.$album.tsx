import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AlbumPage } from "@/components/panel/albums/AlbumPage";
import { queryOf, readListSearch, searchOf } from "@/library/search";

export const Route = createFileRoute("/_panel/albums/$album")({
  validateSearch: readListSearch,
  component: AlbumRoute,
});

function AlbumRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { album } = Route.useParams();
  const query = queryOf(Route.useSearch());
  const navigate = Route.useNavigate();
  return (
    <AlbumPage
      key={album}
      library={api.library}
      id={album}
      page={query.page}
      onPage={(page) => navigate({ search: searchOf({ ...query, page }) })}
      onLeave={() => navigate({ to: "/albums", replace: true })}
    />
  );
}
