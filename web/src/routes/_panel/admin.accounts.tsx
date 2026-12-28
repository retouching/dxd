import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AccountList } from "@/components/panel/admin/accounts/AccountList";
import { queryOf, readListSearch, searchOf } from "@/library/search";

export const Route = createFileRoute("/_panel/admin/accounts")({
  validateSearch: readListSearch,
  component: AccountsRoute,
});

function AccountsRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const query = queryOf(Route.useSearch());
  const navigate = Route.useNavigate();
  const creating = useMatch({ from: "/_panel/admin/accounts/new", shouldThrow: false });
  return (
    <AccountList
      accounts={api.admin.accounts}
      creating={creating !== undefined}
      query={query}
      onQuery={(next) => {
        const typing = next.search !== query.search;
        return navigate({
          to: "/admin/accounts",
          search: searchOf(next),
          replace: typing,
          resetScroll: !typing,
        });
      }}
    />
  );
}
