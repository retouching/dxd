import { Link, useNavigate } from "@tanstack/react-router";
import { type ReactElement, useCallback, useRef } from "react";
import type { SiteAccount, SiteAccounts } from "@/admin/accounts";
import { describeSanction, describeStorage } from "@/admin/describe";
import { CreateAccount } from "@/components/panel/admin/accounts/CreateAccount";
import { ListView } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { MenuLink } from "@/components/panel/MenuLink";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { RowMenu } from "@/components/panel/RowMenu";
import { type Column, Rows } from "@/components/panel/Rows";
import { SearchField } from "@/components/panel/SearchField";
import { ABOVE, type SITE_ACCOUNT_ACTIONS } from "@/components/panel/window/actions";
import { useWindow } from "@/components/panel/window/useWindow";
import type { ListQuery } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatDate } from "@/upload/format";

const COLUMNS: readonly Column<SiteAccount>[] = [
  { title: "Role", value: ({ role }) => role },
  { title: "Storage", value: describeStorage },
  { title: "Since", value: ({ created_at: since }) => formatDate(since) },
];

interface AccountListProps {
  accounts: SiteAccounts;
  /** The window that creates an account is open. */
  creating: boolean;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** Every account of the site. */
export function AccountList({
  accounts,
  creating,
  query: { page, search },
  onQuery,
}: AccountListProps): ReactElement {
  const { account: me, refresh, say } = usePanel();
  const list = useLoad(
    useCallback((signal) => accounts.list({ page, search }, signal), [accounts, page, search]),
  );
  const heading = useRef<HTMLHeadingElement>(null);
  const navigate = useNavigate();
  const { close } = useWindow(creating, heading, () =>
    navigate({ to: "/admin/accounts", search: true, replace: true, resetScroll: false }),
  );
  return (
    <>
      <PageHead
        title="Accounts"
        heading={heading}
        search={
          <SearchField
            label="Search by username"
            value={search}
            onSearch={(next) => onQuery({ page: 1, search: next })}
          />
        }
      >
        <Link to="/admin/accounts/new" {...ABOVE} className={panelButton("main")}>
          Create an account
        </Link>
      </PageHead>
      <ListView
        load={list}
        onPage={(next) => onQuery({ page: next, search })}
        empty={`No account has “${search}” in its username.`}
      >
        {(items) => (
          <Rows
            label="Accounts"
            title="Username"
            items={items}
            name={(account) => <Name account={account} />}
            summary={(account) => `${account.role}, ${describeStorage(account)}`}
            columns={COLUMNS}
            actions={(account) =>
              account.role !== "root" &&
              account.username !== me.username && (
                <RowMenu name={`More for ${account.username}`}>
                  <AccountMenu account={account} />
                </RowMenu>
              )
            }
          />
        )}
      </ListView>
      {creating && (
        <CreateAccount
          create={accounts.create}
          onCreated={({ id, username }) => {
            refresh();
            say(`The account ${username} is created.`);
            return navigate({
              to: "/admin/accounts/$account",
              params: { account: id },
              replace: true,
            });
          }}
          onClose={close}
        />
      )}
    </>
  );
}

function Name({ account }: { account: SiteAccount }): ReactElement {
  const sanction = describeSanction(account);
  return (
    <>
      <Link
        to="/admin/accounts/$account"
        params={{ account: account.id }}
        className="hover:text-accent-dark font-bold hover:underline max-[719px]:wrap-anywhere min-[720px]:block min-[720px]:truncate"
      >
        {account.username}
      </Link>
      {sanction && <p className="text-alert font-bold">{sanction}</p>}
    </>
  );
}

/** The most frequent actions. The page of the account has the other ones. */
function AccountMenu({ account: { id, blocked, banned } }: { account: SiteAccount }): ReactElement {
  const link = (
    action: keyof typeof SITE_ACCOUNT_ACTIONS,
    label: string,
    danger = false,
  ): ReactElement => (
    <MenuLink
      to="/admin/accounts/$account/$action"
      params={{ account: id, action }}
      danger={danger}
    >
      {label}
    </MenuLink>
  );
  return (
    <>
      {link("edit", "Edit the account")}
      {link("password", "Create a reset link")}
      {blocked ? link("unblock", "Allow uploads again") : link("block", "Block uploads")}
      {banned ? link("unban", "End the ban") : link("ban", "Ban", true)}
      {link("delete-files", "Delete all files", true)}
    </>
  );
}
