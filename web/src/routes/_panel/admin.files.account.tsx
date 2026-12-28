import { createFileRoute } from "@tanstack/react-router";

/** The window that chooses whose files to show, which the list shows itself. */
export const Route = createFileRoute("/_panel/admin/files/account")({});
