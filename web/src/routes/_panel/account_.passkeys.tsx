import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { Passkeys } from "@/components/panel/account/Passkeys";

export const Route = createFileRoute("/_panel/account_/passkeys")({
  component: PasskeysRoute,
});

function PasskeysRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const opened = useMatch({
    from: "/_panel/account_/passkeys/$action/{-$item}",
    shouldThrow: false,
  });
  return <Passkeys settings={api.settings} opened={opened?.params} />;
}
