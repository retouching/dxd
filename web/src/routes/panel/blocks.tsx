import type { ReactElement } from "react";
import { Blocks } from "@/components/panel/admin/access/Blocks";
import { BLOCK_ACTIONS, readWindow } from "@/components/panel/window/actions";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): ReactElement {
  return (
    <Blocks
      access={api.admin.access}
      opened={readWindow(BLOCK_ACTIONS, rest)}
      {...useListQuery("/admin/blocks")}
    />
  );
}
