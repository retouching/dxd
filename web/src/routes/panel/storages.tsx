import type { ReactElement } from "react";
import { Storages } from "@/components/panel/admin/site/Storages";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): ReactElement {
  return <Storages site={api.admin.site} />;
}
