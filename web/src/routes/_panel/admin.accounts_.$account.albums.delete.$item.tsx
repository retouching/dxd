import { createFileRoute } from "@tanstack/react-router";

/** The window that deletes one of the albums, which the list shows itself. */
export const Route = createFileRoute("/_panel/admin/accounts_/$account/albums/delete/$item")({});
