import { createFileRoute } from "@tanstack/react-router";

/** The window that deletes one of the files, which the list shows itself. */
export const Route = createFileRoute("/_panel/admin/files/delete/$item")({});
