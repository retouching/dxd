import { createFileRoute } from "@tanstack/react-router";
import { FILE_ACTIONS, readWindow } from "@/components/panel/window/actions";

/** The windows of the page of files, which shows them itself. */
export const Route = createFileRoute("/_panel/files/$action/{-$item}")({
  params: { parse: readWindow(FILE_ACTIONS), priority: 1 },
});
