import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AllAlbums } from "@/components/panel/admin/content/AllAlbums";
import { readListSearch } from "@/library/search";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/admin/albums")({
  validateSearch: readListSearch,
  component: AllAlbumsRoute,
});

function AllAlbumsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const controls = useListQuery({ to: "/admin/albums" }, Route.useSearch());
  const deleting = useMatch({ from: "/_panel/admin/albums/delete/$item", shouldThrow: false });
  const choosing = useMatch({ from: "/_panel/admin/albums/account", shouldThrow: false });
  return (
    <AllAlbums
      content={api.admin.content}
      scope={{ accounts: api.admin.accounts.list, choosing: choosing !== undefined }}
      deleting={deleting?.params.item}
      {...controls}
    />
  );
}
