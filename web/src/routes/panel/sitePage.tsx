import type { VNode } from "preact";
import { PageEditor } from "@/components/panel/admin/site/PageEditor";
import type { PageProps } from "@/router/routes";

export function Page({ api, id }: PageProps): VNode {
  return <PageEditor key={id} site={api.admin.site} name={id} />;
}
