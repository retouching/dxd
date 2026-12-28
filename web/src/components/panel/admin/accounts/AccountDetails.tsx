import { Link, useNavigate } from "@tanstack/react-router";
import { type ReactElement, type ReactNode, useCallback, useRef } from "react";
import type { SiteAccount, SiteAccounts } from "@/admin/accounts";
import { describeLimit, describeSanction, describeStorage } from "@/admin/describe";
import { AccountWindow } from "@/components/panel/admin/accounts/AccountWindow";
import { BackLink } from "@/components/panel/BackLink";
import { Loaded } from "@/components/panel/ListView";
import { ROW_BUTTON } from "@/components/panel/look";
import { PageBody } from "@/components/panel/PageBody";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { type SettingRow, SettingRows } from "@/components/panel/SettingRows";
import { ABOVE, type SITE_ACCOUNT_ACTIONS } from "@/components/panel/window/actions";
import { ToPage } from "@/components/panel/window/ToPage";
import { useWindow } from "@/components/panel/window/useWindow";
import { useLoad } from "@/library/useLoad";
import { formatDate } from "@/upload/format";

type Action = keyof typeof SITE_ACCOUNT_ACTIONS;

const ROLES = { user: "User", admin: "Admin", root: "Root account" } as const;

interface AccountDetailsProps {
  accounts: SiteAccounts;
  id: string;
  /** The window above the page. */
  opened: Action | undefined;
}

/** Everything that an admin can change about one account. */
export function AccountDetails({ accounts, id, opened }: AccountDetailsProps): ReactElement {
  const load = useLoad(useCallback((signal) => accounts.one(id, signal), [accounts, id]));
  return (
    <>
      {load.state.status !== "ready" && (
        <PageHead title="Account" back={<BackLink to="/admin/accounts" page="Accounts" />} />
      )}
      <Loaded load={load}>
        {(account) => (
          <Details accounts={accounts} account={account} opened={opened} onChange={load.reload} />
        )}
      </Loaded>
    </>
  );
}

interface DetailsProps extends Pick<AccountDetailsProps, "accounts" | "opened"> {
  account: SiteAccount;
  onChange: () => void;
}

function Details({ accounts, account, opened, onChange }: DetailsProps): ReactElement {
  const { account: me, refresh, say } = usePanel();
  const heading = useRef<HTMLHeadingElement>(null);
  const navigate = useNavigate();
  const toPage = (): Promise<void> =>
    navigate({
      to: "/admin/accounts/$account",
      params: { account: account.id },
      replace: true,
      resetScroll: false,
    });
  const { close, finish } = useWindow(opened !== undefined, heading, toPage);
  const own = account.username === me.username;
  const fixed = own || account.role === "root";
  const sanction = describeSanction(account);

  return (
    <>
      <PageHead
        title={account.username}
        heading={heading}
        back={<BackLink to="/admin/accounts" page="Accounts" />}
        note={
          <>
            <p>
              {ROLES[account.role]} since {formatDate(account.created_at)},{" "}
              {describeStorage(account)} used
            </p>
            {sanction && <p className="text-alert mt-1 font-bold">{sanction}</p>}
          </>
        }
      />
      {fixed ? (
        <Fixed own={own} />
      ) : (
        <PageBody>
          <SettingRows label="Actions on the account" rows={rowsOf(account)} />
        </PageBody>
      )}
      {opened &&
        (fixed ? (
          <ToPage open={toPage} />
        ) : (
          <AccountWindow
            key={opened}
            action={opened}
            account={account}
            accounts={accounts}
            onDone={(message) => {
              finish();
              onChange();
              say(message);
            }}
            onDeleted={(message) => {
              refresh();
              say(message);
              return navigate({ to: "/admin/accounts", replace: true });
            }}
            onClose={close}
          />
        ))}
    </>
  );
}

/** What the page says about an account that it cannot change. */
function Fixed({ own }: { own: boolean }): ReactElement {
  return own ? (
    <p className="pt-4">
      This is your account. Change it in{" "}
      <Link to="/account" className="text-link hover:text-accent-dark underline">
        Account
      </Link>
      .
    </p>
  ) : (
    <p className="pt-4">The root account changes from the command line of the server.</p>
  );
}

function rowsOf(account: SiteAccount): readonly SettingRow[] {
  const { id, role, blocked, banned, two_factor: twoFactor } = account;
  const button = (action: Action, label: ReactNode): ReactElement => (
    <Link
      to="/admin/accounts/$account/$action"
      params={{ account: id, action }}
      {...ABOVE}
      className={ROW_BUTTON}
    >
      {label}
    </Link>
  );
  return [
    {
      title: "Username, role and storage",
      text: `${ROLES[role]}, ${describeLimit(account)}.`,
      action: button("edit", "Edit"),
    },
    {
      title: "Password",
      text: "A reset link lets this person choose a new one.",
      action: button("password", "Reset"),
    },
    {
      title: "Two-factor login",
      text: twoFactor ? "On. Remove it for somebody who lost their phone and their codes." : "Off.",
      ...(twoFactor && { action: button("two-factor", "Remove") }),
    },
    {
      title: "Passkeys",
      text: "Remove all of them, for example after the loss of a device.",
      action: button("passkeys", "Remove"),
    },
    {
      title: "API key",
      text: "ShareX sends files with it.",
      action: button("api-key", "Revoke"),
    },
    {
      title: "Uploads",
      text: blocked ? "Blocked. The files that are online stay there." : "Allowed.",
      action: blocked ? button("unblock", "Unblock") : button("block", "Block"),
    },
    {
      title: "Login",
      text: banned ? "Banned." : "Allowed.",
      action: banned ? button("unban", "Unban") : button("ban", "Ban"),
    },
    {
      title: "Delete all the files",
      text: "The albums stay, without their files.",
      action: button("delete-files", "Delete"),
    },
    {
      title: "Delete the account",
      text: "Its files and its albums are deleted too.",
      action: button("delete", "Delete"),
    },
  ];
}
