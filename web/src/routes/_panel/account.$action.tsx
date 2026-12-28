import { createFileRoute } from "@tanstack/react-router";
import { ACCOUNT_ACTIONS, readWindow } from "@/components/panel/window/actions";

/** The windows of the page of the account, which shows them itself. */
export const Route = createFileRoute("/_panel/account/$action")({
  params: { parse: readWindow(ACCOUNT_ACTIONS), priority: 1 },
});
