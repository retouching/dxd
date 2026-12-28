import type { ReactElement } from "react";
import { AccountList } from "@/components/panel/admin/accounts/AccountList";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): ReactElement {
  return (
    <AccountList
      accounts={api.admin.accounts}
      creating={rest.length > 0}
      {...useListQuery("/admin/accounts")}
    />
  );
}
