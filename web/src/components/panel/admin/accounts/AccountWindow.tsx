import type { VNode } from "preact";
import type { SiteAccount, SiteAccounts } from "@/admin/accounts";
import { EditAccount } from "@/components/panel/admin/accounts/EditAccount";
import { ResetLinkDialog } from "@/components/panel/admin/accounts/ResetLinkDialog";
import { SanctionDialog } from "@/components/panel/admin/SanctionDialog";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { usePanel } from "@/components/panel/panelContext";
import type { SITE_ACCOUNT_ACTIONS } from "@/components/panel/window/actions";

type Action = keyof typeof SITE_ACCOUNT_ACTIONS;

interface AccountWindowProps {
  action: Action;
  account: SiteAccount;
  accounts: SiteAccounts;
  onDone: (message: string) => void;
  onDeleted: (message: string) => void;
  onClose: () => void;
}

/** The actions that only need a confirmation. */
type Plain = Exclude<Action, "edit" | "password" | "block" | "ban">;

interface PlainTexts {
  title: string;
  text: string;
  button: string;
  running: string;
  done: string;
  run: (accounts: SiteAccounts) => (id: string) => Promise<void>;
}

const PLAIN: Readonly<Record<Plain, PlainTexts>> = {
  "two-factor": {
    title: "Remove two-factor login?",
    text: "The password of the account is then enough to log in. An admin has to set it up again at the next login.",
    button: "Remove it",
    running: "Removing…",
    done: "Two-factor login is off for this account.",
    run: ({ removeTwoFactor }) => removeTwoFactor,
  },
  passkeys: {
    title: "Remove all the passkeys?",
    text: "They cannot log in any more. The account can add new ones.",
    button: "Remove them",
    running: "Removing…",
    done: "The account has no passkey any more.",
    run: ({ removePasskeys }) => removePasskeys,
  },
  "api-key": {
    title: "Revoke the API key?",
    text: "ShareX and the other programs of this person cannot send files any more. The files that they sent stay online.",
    button: "Revoke it",
    running: "Revoking…",
    done: "The account has no API key any more.",
    run: ({ revokeKey }) => revokeKey,
  },
  unblock: {
    title: "Allow the uploads again?",
    text: "The account can send files again at once.",
    button: "Allow them",
    running: "Allowing…",
    done: "The account can upload files again.",
    run: ({ unblock }) => unblock,
  },
  unban: {
    title: "End the ban?",
    text: "The account can log in again at once.",
    button: "End it",
    running: "Ending…",
    done: "The account can log in again.",
    run: ({ unban }) => unban,
  },
  "delete-files": {
    title: "Delete all the files of this account?",
    text: "They leave the lists at once, then the server deletes them one by one. They cannot be restored.",
    button: "Delete them all",
    running: "Deleting…",
    done: "The files of the account are being deleted.",
    run: ({ deleteFiles }) => deleteFiles,
  },
  delete: {
    title: "Delete this account?",
    text: "The account closes at once. Its files and its albums are deleted, and nothing can be restored.",
    button: "Delete it",
    running: "Deleting…",
    done: "The account is deleted.",
    run: ({ remove }) => remove,
  },
};

export function AccountWindow({
  action,
  account: { id, username, ...account },
  accounts,
  onDone,
  onDeleted,
  onClose,
}: AccountWindowProps): VNode {
  const { confirmed } = usePanel();
  switch (action) {
    case "edit":
      return (
        <EditAccount
          account={{ id, username, ...account }}
          change={async (choices) => {
            await confirmed(() => accounts.change(id, choices));
            onDone("The account is changed.");
          }}
          onClose={onClose}
        />
      );
    case "password":
      return (
        <ResetLinkDialog
          username={username}
          create={() => confirmed(() => accounts.resetPassword(id))}
          onClose={onClose}
        />
      );
    case "block":
      return (
        <SanctionDialog
          title={`Block the uploads of ${username}?`}
          text="The account can still log in, and its files stay online."
          button="Block"
          running="Blocking…"
          send={async ({ duration }) => {
            await confirmed(() => accounts.block(id, duration));
            onDone("The account cannot upload files any more.");
          }}
          onClose={onClose}
        />
      );
    case "ban":
      return (
        <SanctionDialog
          title={`Ban ${username}?`}
          text="The account is logged out everywhere and cannot log in."
          button="Ban"
          running="Banning…"
          option="Delete its files too"
          send={async ({ duration, checked }) => {
            await confirmed(() => accounts.ban(id, duration, checked));
            onDone("The account is banned.");
          }}
          onClose={onClose}
        />
      );
    default: {
      const { done, run, ...texts } = PLAIN[action];
      return (
        <ConfirmDialog
          {...texts}
          action={async () => {
            await confirmed(() => run(accounts)(id));
            (action === "delete" ? onDeleted : onDone)(done);
          }}
          onClose={onClose}
        />
      );
    }
  }
}
