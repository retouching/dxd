import { Link, useNavigate } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import type { SiteAccount, SiteAccounts } from "@/admin/accounts";
import { describeLimit } from "@/admin/describe";
import { AccountWindow } from "@/components/panel/admin/accounts/AccountWindow";
import type { OpenedAccount } from "@/components/panel/admin/accounts/openedAccount";
import { ROLES } from "@/components/panel/admin/accounts/roles";
import { ROW_BUTTON } from "@/components/panel/look";
import { PageBody } from "@/components/panel/PageBody";
import { usePanel } from "@/components/panel/panelContext";
import { type SettingRow, SettingRows } from "@/components/panel/SettingRows";
import { ABOVE, type SITE_ACCOUNT_ACTIONS } from "@/components/panel/window/actions";
import { ToPage } from "@/components/panel/window/ToPage";
import { useWindow } from "@/components/panel/window/useWindow";

type Action = keyof typeof SITE_ACCOUNT_ACTIONS;

interface AccountDetailsProps {
  accounts: SiteAccounts;
  opened: OpenedAccount;
  /** The window above the page. */
  window: Action | undefined;
}

/** Everything that an admin can change about one account. */
export function AccountDetails({ accounts, opened, window }: AccountDetailsProps): ReactElement {
  const { account, heading, onChange } = opened;
  const { account: me, refresh, say } = usePanel();
  const navigate = useNavigate();
  const toPage = (): Promise<void> =>
    navigate({
      to: "/admin/accounts/$account",
      params: { account: account.id },
      replace: true,
      resetScroll: false,
    });
  const { close, finish } = useWindow(window !== undefined, heading, toPage);
  const own = account.username === me.username;
  const fixed = own || account.role === "root";

  return (
    <>
      {fixed ? (
        <Fixed own={own} />
      ) : (
        <PageBody>
          <SettingRows label="Actions on the account" rows={rowsOf(account)} />
        </PageBody>
      )}
      {window &&
        (fixed ? (
          <ToPage open={toPage} />
        ) : (
          <AccountWindow
            key={window}
            action={window}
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
