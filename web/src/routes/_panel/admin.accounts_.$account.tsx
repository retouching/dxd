import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AccountDetails } from "@/components/panel/admin/accounts/AccountDetails";

export const Route = createFileRoute("/_panel/admin/accounts_/$account")({
  component: AccountRoute,
});

function AccountRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const { account } = Route.useParams();
  const opened = useMatch({
    from: "/_panel/admin/accounts_/$account/$action",
    shouldThrow: false,
  });
  return (
    <AccountDetails
      key={account}
      accounts={api.admin.accounts}
      id={account}
      opened={opened?.params.action}
    />
  );
}
