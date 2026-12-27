import { createFileRoute } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Files } from "@/components/panel/files/Files";
import { queryOf, readListSearch, searchOf } from "@/library/search";

export const Route = createFileRoute("/_panel/files")({
  validateSearch: readListSearch,
  component: FilesRoute,
});

function FilesRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const query = queryOf(Route.useSearch());
  const navigate = Route.useNavigate();
  return (
    <Files
      library={api.library}
      query={query}
      onQuery={(next) => {
        const typing = next.search !== query.search;
        return navigate({ search: searchOf(next), replace: typing, resetScroll: !typing });
      }}
    />
  );
}
