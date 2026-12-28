import type { VNode } from "preact";
import { Storages } from "@/components/panel/admin/site/Storages";
import type { PageProps } from "@/router/routes";

export function Page({ api }: PageProps): VNode {
  return <Storages site={api.admin.site} />;
}
