import type { ReactElement } from "react";
import { Pages } from "@/components/panel/admin/site/Pages";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): ReactElement {
  return <Pages site={api.admin.site} />;
}
