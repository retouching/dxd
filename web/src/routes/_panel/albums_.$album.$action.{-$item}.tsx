import { createFileRoute } from "@tanstack/react-router";
import { ALBUM_ACTIONS, readWindow } from "@/components/panel/window/actions";

/** The windows of the page of an album, which shows them itself. */
export const Route = createFileRoute("/_panel/albums_/$album/$action/{-$item}")({
  params: { parse: readWindow(ALBUM_ACTIONS), priority: 1 },
});
