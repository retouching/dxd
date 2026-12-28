import type { VNode } from "preact";
import { Overview } from "@/components/panel/admin/site/Overview";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): VNode {
  return <Overview site={api.admin.site} />;
}
