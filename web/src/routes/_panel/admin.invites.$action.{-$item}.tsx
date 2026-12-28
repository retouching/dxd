import { createFileRoute } from "@tanstack/react-router";
import { INVITE_ACTIONS, readWindow } from "@/components/panel/window/actions";

/** The windows of the invites, which the list shows itself. */
export const Route = createFileRoute("/_panel/admin/invites/$action/{-$item}")({
  params: { parse: readWindow(INVITE_ACTIONS), priority: 1 },
});
