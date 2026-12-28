import { createFileRoute } from "@tanstack/react-router";
import { readWindow, SITE_ACCOUNT_ACTIONS } from "@/components/panel/window/actions";

/** The windows of the page of an account, which shows them itself. */
export const Route = createFileRoute("/_panel/admin/accounts_/$account/$action")({
  params: { parse: readWindow(SITE_ACCOUNT_ACTIONS), priority: 1 },
});
