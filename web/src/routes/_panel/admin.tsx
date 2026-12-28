import { createFileRoute, Outlet } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AdminOnly } from "@/components/panel/admin/AdminOnly";

export const Route = createFileRoute("/_panel/admin")({
  component: AdminRoute,
});

/** Every page that is only for admins. */
function AdminRoute(): ReactElement {
  return (
    <AdminOnly>
      <Outlet />
    </AdminOnly>
  );
}
