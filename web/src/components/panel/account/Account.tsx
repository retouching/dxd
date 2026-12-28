import type { ComponentChildren, VNode } from "preact";
import { useCallback, useRef } from "preact/hooks";
import type { AccountSettings } from "@/account/settings";
import type { Account } from "@/account/types";
import { ApiKeyWindow } from "@/components/panel/account/ApiKeyWindow";
import { ChangePassword } from "@/components/panel/account/ChangePassword";
import { ShareXWindow } from "@/components/panel/account/ShareXWindow";
import { TwoFactor } from "@/components/panel/account/TwoFactor";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { ROW_BUTTON } from "@/components/panel/look";
import { PageBody } from "@/components/panel/PageBody";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { type SettingRow, SettingRows } from "@/components/panel/SettingRows";
import { ABOVE, type ACCOUNT_ACTIONS, CLOSED } from "@/components/panel/window/actions";
import { ToPage } from "@/components/panel/window/ToPage";
import { useWindow } from "@/components/panel/window/useWindow";
import { useLoad } from "@/library/useLoad";
import { Link } from "@/router/Link";
import { useRouter } from "@/router/routerContext";
import { formatDate } from "@/upload/format";

type Action = keyof typeof ACCOUNT_ACTIONS;

/** What the server refuses to the root account. */
const NOT_FOR_ROOT: readonly Action[] = ["password", "two-factor", "delete"];

interface AccountPageProps {
  settings: AccountSettings;
  /** The window above the settings. */
  opened: Action | undefined;
  /** The account is deleted. */
  onDeleted: () => Promise<void>;
}

/** The settings of the account that is logged in. */
export function AccountPage({ settings, opened, onDeleted }: AccountPageProps): VNode {
  const { account, say } = usePanel();
  const heading = useRef<HTMLHeadingElement>(null);
  const { go } = useRouter();
  const toPage = (): Promise<void> => go("/account", CLOSED);
  const { close, finish } = useWindow(opened !== undefined, heading, toPage);
  const root = account.role === "root";

  return (
    <>
      <PageHead
        title="Account"
        heading={heading}
        note={
          root &&
          "This is the root account. Its password and its two-factor login change from the command line of the server."
        }
      />
      <PageBody>
        <SettingRows
          label="Settings of the account"
          rows={root ? commonRows(account) : allRows(account, settings)}
        />
      </PageBody>
      {opened &&
        (root && NOT_FOR_ROOT.includes(opened) ? (
          <ToPage open={toPage} />
        ) : (
          <AccountWindow
            key={opened}
            action={opened}
            settings={settings}
            onDone={(message) => {
              finish();
              say(message);
            }}
            onDeleted={onDeleted}
            onClose={close}
          />
        ))}
    </>
  );
}

function commonRows({ api_key: key }: Account): readonly SettingRow[] {
  return [
    {
      title: "API key",
      text: key
        ? `Created on ${formatDate(key.created_at)}, for ShareX and other programs.`
        : "ShareX and other programs can send files here with it.",
      action: <OpenButton action="api-key">{key ? "Manage" : "Set up"}</OpenButton>,
    },
    {
      title: "ShareX",
      text: "A screenshot program for Windows. It sends files here with a config.",
      action: <OpenButton action="sharex">Set up</OpenButton>,
    },
    {
      title: "Delete all the files",
      text: "Your albums stay, without their files.",
      action: <OpenButton action="delete-files">Delete</OpenButton>,
    },
  ];
}

function allRows(account: Account, settings: AccountSettings): readonly SettingRow[] {
  return [
    {
      title: "Password",
      text: "Changing it logs out your other devices.",
      action: <OpenButton action="password">Change</OpenButton>,
    },
    {
      title: "Two-factor login",
      text: account.two_factor
        ? "On. A login asks for a code of your app after the password."
        : "Off. Your password is enough to log in.",
      action: (
        <OpenButton action="two-factor">{account.two_factor ? "Manage" : "Set up"}</OpenButton>
      ),
    },
    {
      title: "Passkeys",
      text: <PasskeyNames settings={settings} />,
      action: (
        <Link to="/account/passkeys" className={ROW_BUTTON}>
          Manage
        </Link>
      ),
    },
    ...commonRows(account),
    {
      title: "Delete the account",
      text: "Its files and its albums are deleted too.",
      action: <OpenButton action="delete">Delete</OpenButton>,
    },
  ];
}

function OpenButton({ action, children }: { action: Action; children: ComponentChildren }): VNode {
  return (
    <Link to={`/account/${action}`} {...ABOVE} className={ROW_BUTTON}>
      {children}
    </Link>
  );
}

/** The names of the passkeys, once the server has sent them. */
function PasskeyNames({ settings }: Pick<AccountPageProps, "settings">): VNode {
  const { state } = useLoad(useCallback((signal) => settings.passkeys(signal), [settings]));
  const names = state.status === "ready" ? state.value.map(({ name }) => name) : [];
  return (
    <span className="wrap-anywhere">
      {names.length > 0
        ? `${names.length}: ${names.join(", ")}`
        : "They log in with a fingerprint, a face or the code of a device, without a password."}
    </span>
  );
}

interface AccountWindowProps extends Pick<AccountPageProps, "settings" | "onDeleted"> {
  action: Action;
  onDone: (message: string) => void;
  onClose: () => void;
}

function AccountWindow({
  action,
  settings,
  onDone,
  onDeleted,
  onClose,
}: AccountWindowProps): VNode {
  const { account, confirmed, refresh } = usePanel();
  switch (action) {
    case "password":
      return (
        <ChangePassword
          changePassword={(password) => confirmed(() => settings.changePassword(password))}
          onChanged={() => onDone("Your password is changed.")}
          onClose={onClose}
        />
      );
    case "two-factor":
      return <TwoFactor settings={settings} onDone={onDone} onClose={onClose} />;
    case "api-key":
      return <ApiKeyWindow settings={settings} onDone={onDone} onClose={onClose} />;
    case "sharex":
      return <ShareXWindow settings={settings} onClose={onClose} />;
    case "delete-files":
      return (
        <ConfirmDialog
          title="Delete all your files?"
          text="They leave your lists at once, then the server deletes them one by one. They cannot be restored."
          button="Delete them all"
          running="Deleting…"
          action={async () => {
            await confirmed(settings.deleteFiles);
            refresh();
            onDone("Your files are being deleted.");
          }}
          onClose={onClose}
        />
      );
    case "delete":
      return (
        <ConfirmDialog
          title={`Delete the account ${account.username}?`}
          text="The account closes at once, on every device. Its files and its albums are deleted, and nothing can be restored."
          button="Delete it"
          running="Deleting…"
          action={async () => {
            await confirmed(settings.deleteAccount);
            await onDeleted();
          }}
          onClose={onClose}
        />
      );
  }
}
