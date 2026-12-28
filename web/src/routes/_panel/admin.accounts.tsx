import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AccountList } from "@/components/panel/admin/accounts/AccountList";
import { readListSearch } from "@/library/search";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/admin/accounts")({
  validateSearch: readListSearch,
  component: AccountsRoute,
});

function AccountsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const controls = useListQuery({ to: "/admin/accounts" }, Route.useSearch());
  const creating = useMatch({ from: "/_panel/admin/accounts/new", shouldThrow: false });
  return (
    <AccountList accounts={api.admin.accounts} creating={creating !== undefined} {...controls} />
  );
}
