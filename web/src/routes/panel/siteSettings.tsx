import type { VNode } from "preact";
import { Settings } from "@/components/panel/admin/site/Settings";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): VNode {
  return <Settings site={api.admin.site} />;
}
