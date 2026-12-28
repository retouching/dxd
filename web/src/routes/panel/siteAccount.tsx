import type { ReactElement } from "react";
import { AccountDetails } from "@/components/panel/admin/accounts/AccountDetails";
import { AccountPage } from "@/components/panel/admin/accounts/AccountPage";
import { AllAlbums } from "@/components/panel/admin/content/AllAlbums";
import { AllFiles } from "@/components/panel/admin/content/AllFiles";
import { SearchField } from "@/components/panel/SearchField";
import { ONE_ACTIONS, readWindow, SITE_ACCOUNT_ACTIONS } from "@/components/panel/window/actions";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

const LISTS = { files: AllFiles, albums: AllAlbums } as const;

/** The page of an account, on the tab of its address. */
export function Page({ api, place, id, rest }: PageProps): ReactElement {
  const { accounts, content } = api.admin;
  const [, , , kind] = place.path.slice(1).split("/");
  const tab = kind === "files" || kind === "albums" ? kind : undefined;
  const controls = useListQuery(`/admin/accounts/${id}/${tab ?? "files"}`);
  return (
    <AccountPage
      key={id}
      accounts={accounts}
      content={content}
      id={id}
      tab={tab ?? "account"}
      search={
        tab && (
          <SearchField
            key={tab}
            label="Search by name"
            value={controls.query.search}
            onSearch={(search) => controls.onQuery({ page: 1, search })}
          />
        )
      }
    >
      {(opened) => {
        if (tab) {
          const List = LISTS[tab];
          return (
            <List
              content={content}
              scope={{ opened }}
              deleting={readWindow(ONE_ACTIONS, rest)?.item}
              {...controls}
            />
          );
        }
        return (
          <AccountDetails
            accounts={accounts}
            opened={opened}
            window={readWindow(SITE_ACCOUNT_ACTIONS, rest)?.action}
          />
        );
      }}
    </AccountPage>
  );
}
