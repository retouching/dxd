import { createFileRoute } from "@tanstack/react-router";
import { PASSKEY_ACTIONS, readWindow } from "@/components/panel/window/actions";

/** The windows of the page of passkeys, which shows them itself. */
export const Route = createFileRoute("/_panel/account_/passkeys/$action/{-$item}")({
  params: { parse: readWindow(PASSKEY_ACTIONS), priority: 1 },
});
