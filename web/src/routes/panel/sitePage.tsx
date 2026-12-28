import type { ReactElement } from "react";
import { PageEditor } from "@/components/panel/admin/site/PageEditor";
import type { PageProps } from "@/router/routes";

export function Page({ api, id }: PageProps): ReactElement {
  return <PageEditor key={id} site={api.admin.site} name={id} />;
}
