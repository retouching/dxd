import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AllFiles } from "@/components/panel/admin/content/AllFiles";
import { readListSearch } from "@/library/search";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/admin/files")({
  validateSearch: readListSearch,
  component: AllFilesRoute,
});

function AllFilesRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const controls = useListQuery({ to: "/admin/files" }, Route.useSearch());
  const deleting = useMatch({ from: "/_panel/admin/files/delete/$item", shouldThrow: false });
  const choosing = useMatch({ from: "/_panel/admin/files/account", shouldThrow: false });
  return (
    <AllFiles
      content={api.admin.content}
      scope={{ accounts: api.admin.accounts.list, choosing: choosing !== undefined }}
      deleting={deleting?.params.item}
      {...controls}
    />
  );
}
