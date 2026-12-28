import type { ReactElement } from "react";
import { Settings } from "@/components/panel/admin/site/Settings";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): ReactElement {
  return <Settings site={api.admin.site} />;
}
