import type { VNode } from "preact";
import { Pages } from "@/components/panel/admin/site/Pages";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): VNode {
  return <Pages site={api.admin.site} />;
}
