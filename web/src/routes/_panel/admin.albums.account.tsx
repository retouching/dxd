import { createFileRoute } from "@tanstack/react-router";

/** The window that chooses whose albums to show, which the list shows itself. */
export const Route = createFileRoute("/_panel/admin/albums/account")({});
