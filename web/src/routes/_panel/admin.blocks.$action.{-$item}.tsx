import { createFileRoute } from "@tanstack/react-router";
import { BLOCK_ACTIONS, readWindow } from "@/components/panel/window/actions";

/** The windows of the blocked addresses, which the list shows itself. */
export const Route = createFileRoute("/_panel/admin/blocks/$action/{-$item}")({
  params: { parse: readWindow(BLOCK_ACTIONS), priority: 1 },
});
