import type { ReactElement } from "react";
import { Overview } from "@/components/panel/admin/site/Overview";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): ReactElement {
  return <Overview site={api.admin.site} />;
}
