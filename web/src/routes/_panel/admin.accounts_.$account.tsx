import { createFileRoute, useMatch } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { AccountDetails } from "@/components/panel/admin/accounts/AccountDetails";
import { AccountPage } from "@/components/panel/admin/accounts/AccountPage";
import { AllAlbums } from "@/components/panel/admin/content/AllAlbums";
import { AllFiles } from "@/components/panel/admin/content/AllFiles";
import { SearchField } from "@/components/panel/SearchField";
import { useListQuery } from "@/library/useListQuery";

export const Route = createFileRoute("/_panel/admin/accounts_/$account")({
  component: AccountRoute,
});

/** The page of an account, on the tab of its address. */
function AccountRoute(): ReactElement {
  const { accounts, content } = Route.useRouteContext().api.admin;
  const { account } = Route.useParams();
  const files = useMatch({ from: "/_panel/admin/accounts_/$account/files", shouldThrow: false });
  const albums = useMatch({ from: "/_panel/admin/accounts_/$account/albums", shouldThrow: false });
  const file = useMatch({
    from: "/_panel/admin/accounts_/$account/files/delete/$item",
    shouldThrow: false,
  });
  const album = useMatch({
    from: "/_panel/admin/accounts_/$account/albums/delete/$item",
    shouldThrow: false,
  });
  const action = useMatch({ from: "/_panel/admin/accounts_/$account/$action", shouldThrow: false });
  const kind = (files && "files") ?? (albums && "albums");
  const controls = useListQuery(
    { to: `/admin/accounts/$account/${kind ?? "files"}`, params: { account } },
    (files ?? albums)?.search ?? {},
  );
  return (
    <AccountPage
      key={account}
      accounts={accounts}
      content={content}
      id={account}
      tab={kind ?? "account"}
      search={
        kind && (
          <SearchField
            key={kind}
            label="Search by name"
            value={controls.query.search}
            onSearch={(search) => controls.onQuery({ page: 1, search })}
          />
        )
      }
    >
      {(opened) => {
        const list = { content, scope: { opened }, ...controls };
        if (files) {
          return <AllFiles {...list} deleting={file?.params.item} />;
        }
        if (albums) {
          return <AllAlbums {...list} deleting={album?.params.item} />;
        }
        return (
          <AccountDetails accounts={accounts} opened={opened} window={action?.params.action} />
        );
      }}
    </AccountPage>
  );
}
