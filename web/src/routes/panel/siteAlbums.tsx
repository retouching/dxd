import type { ReactElement } from "react";
import { AllAlbums } from "@/components/panel/admin/content/AllAlbums";
import { readWindow, SITE_LIST_ACTIONS } from "@/components/panel/window/actions";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): ReactElement {
  const opened = readWindow(SITE_LIST_ACTIONS, rest);
  return (
    <AllAlbums
      content={api.admin.content}
      scope={{ accounts: api.admin.accounts.list, choosing: opened?.action === "account" }}
      deleting={opened?.item}
      {...useListQuery("/admin/albums")}
    />
  );
}
