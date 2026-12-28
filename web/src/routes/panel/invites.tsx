import type { ReactElement } from "react";
import { Invites } from "@/components/panel/admin/access/Invites";
import { INVITE_ACTIONS, readWindow } from "@/components/panel/window/actions";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): ReactElement {
  return (
    <Invites
      access={api.admin.access}
      opened={readWindow(INVITE_ACTIONS, rest)}
      {...useListQuery("/admin/invites")}
    />
  );
}
