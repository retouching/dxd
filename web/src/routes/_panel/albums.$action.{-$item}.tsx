import { createFileRoute } from "@tanstack/react-router";
import { ALBUMS_ACTIONS, readWindow } from "@/components/panel/window/actions";

/** The windows of the page of albums, which shows them itself. */
export const Route = createFileRoute("/_panel/albums/$action/{-$item}")({
  params: { parse: readWindow(ALBUMS_ACTIONS), priority: 1 },
});
