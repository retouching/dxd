import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AccountPage } from "@/components/panel/account/Account";

export const Route = createFileRoute("/_panel/account")({
  component: AccountRoute,
});

function AccountRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const navigate = Route.useNavigate();
  const opened = useMatch({ from: "/_panel/account/$action", shouldThrow: false });
  return (
    <AccountPage
      settings={api.settings}
      opened={opened?.params.action}
      onDeleted={async () => {
        await api.logOut(); // the browser forgets the session
        await navigate({ to: "/" });
      }}
    />
  );
}
