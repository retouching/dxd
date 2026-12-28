import { Link, useNavigate } from "@tanstack/react-router";
import { type ReactElement, useCallback, useRef, useState } from "react";
import { hasPasskeys } from "@/account/passkey";
import {
  type AccountSettings,
  checkPasskeyName,
  MOST_PASSKEYS,
  type Passkey,
} from "@/account/settings";
import { Field } from "@/components/form/Field";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { Loaded } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { MenuLink } from "@/components/panel/MenuLink";
import { PageBody } from "@/components/panel/PageBody";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { RenameDialog } from "@/components/panel/RenameDialog";
import { RowMenu } from "@/components/panel/RowMenu";
import { type Column, Rows } from "@/components/panel/Rows";
import { ABOVE, type OpenWindow, type PASSKEY_ACTIONS } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import { useWindow } from "@/components/panel/window/useWindow";
import { useLoad } from "@/library/useLoad";
import { formatDate, formatShortDate } from "@/upload/format";

const COLUMNS: readonly Column<Passkey>[] = [
  { title: "Added", value: ({ created_at: added }) => formatDate(added) },
  {
    title: "Last used",
    value: ({ last_used_at: used }) => (used === null ? "never" : formatDate(used)),
  },
];

type Action = keyof typeof PASSKEY_ACTIONS;

interface PasskeysProps {
  settings: AccountSettings;
  /** The window above the list. */
  opened: OpenWindow<Action> | undefined;
}

/** The passkeys of the account. */
export function Passkeys({ settings, opened }: PasskeysProps): ReactElement {
  const { say } = usePanel();
  const list = useLoad(useCallback((signal) => settings.passkeys(signal), [settings]));
  const heading = useRef<HTMLHeadingElement>(null);
  const navigate = useNavigate();
  const { close, finish } = useWindow(opened !== undefined, heading, () =>
    navigate({ to: "/account/passkeys", search: true, replace: true, resetScroll: false }),
  );

  function done(message: string): void {
    finish();
    list.reload();
    say(message);
  }

  return (
    <>
      <PageHead
        title="Passkeys"
        heading={heading}
        back={
          <Link
            to="/account"
            className="text-link hover:text-accent-dark inline-flex items-center underline pointer-coarse:min-h-10"
          >
            ← Account
          </Link>
        }
      >
        {hasPasskeys() && (
          <Link
            to="/account/passkeys/$action/{-$item}"
            params={{ action: "new" }}
            {...ABOVE}
            className={panelButton("main")}
          >
            Add a passkey
          </Link>
        )}
      </PageHead>
      <p className="mb-3 text-pretty">
        {hasPasskeys()
          ? `A passkey stays on a device or in a password manager, and logs in without your password or a code. An account has ${MOST_PASSKEYS} at most.`
          : "This browser cannot make a passkey. Add one with another browser."}
      </p>
      <Loaded load={list}>
        {(passkeys) =>
          passkeys.length === 0 ? (
            <p className="border-ink grid grow place-content-center border-t-2 border-dotted py-6 text-center">
              This account has no passkey yet.
            </p>
          ) : (
            <PageBody>
              <Rows
                label="Passkeys"
                title="Name"
                items={passkeys}
                name={({ name }) => <b className="wrap-anywhere">{name}</b>}
                summary={({ created_at: added, last_used_at: used }) =>
                  used === null
                    ? `added on ${formatShortDate(added)}, never used`
                    : `last used on ${formatShortDate(used)}`
                }
                columns={COLUMNS}
                actions={(passkey) => (
                  <RowMenu name={`More for ${passkey.name}`}>
                    <MenuLink
                      to="/account/passkeys/$action/{-$item}"
                      params={{ action: "rename", item: passkey.id }}
                      {...ABOVE}
                    >
                      Rename
                    </MenuLink>
                    <MenuLink
                      to="/account/passkeys/$action/{-$item}"
                      params={{ action: "remove", item: passkey.id }}
                      danger
                      {...ABOVE}
                    >
                      Remove
                    </MenuLink>
                  </RowMenu>
                )}
              />
            </PageBody>
          )
        }
      </Loaded>
      {opened && list.state.status === "ready" && (
        <PasskeyWindow
          key={`${opened.action} ${opened.item}`}
          opened={opened}
          passkeys={list.state.value}
          settings={settings}
          onDone={done}
          onClose={close}
        />
      )}
    </>
  );
}

interface PasskeyWindowProps {
  opened: OpenWindow<Action>;
  passkeys: readonly Passkey[];
  settings: AccountSettings;
  onDone: (message: string) => void;
  onClose: () => void;
}

function PasskeyWindow({
  opened: { action, item },
  passkeys,
  settings,
  onDone,
  onClose,
}: PasskeyWindowProps): ReactElement {
  const { confirmed } = usePanel();
  if (action === "new") {
    return (
      <AddPasskey
        add={async (name) => {
          await confirmed(() => settings.addPasskey(name));
          onDone("The passkey is ready.");
        }}
        onClose={onClose}
      />
    );
  }
  return (
    <Subject
      item={passkeys.find(({ id }) => id === item)}
      load={() => Promise.reject(new Error("This passkey does not exist."))}
      onClose={onClose}
    >
      {({ id, name }) =>
        action === "rename" ? (
          <RenameDialog
            title="Rename the passkey"
            name={name}
            check={checkPasskeyName}
            rename={async (next) => {
              await confirmed(() => settings.renamePasskey(id, next));
              onDone("The passkey has its new name.");
            }}
            onClose={onClose}
          />
        ) : (
          <ConfirmDialog
            title={`Remove ${name}?`}
            text="This passkey cannot log in any more. Delete it on your device too."
            button="Remove"
            running="Removing…"
            action={async () => {
              await confirmed(() => settings.removePasskey(id));
              onDone("The passkey is removed.");
            }}
            onClose={onClose}
          />
        )
      }
    </Subject>
  );
}

interface AddPasskeyProps {
  add: (name: string) => Promise<void>;
  onClose: () => void;
}

function AddPasskey({ add, onClose }: AddPasskeyProps): ReactElement {
  const [name, setName] = useState("");
  return (
    <FormDialog
      title="Add a passkey"
      text={<p>Your browser asks where to keep it.</p>}
      values={{ name }}
      check={(values) => {
        const mistake = checkPasskeyName(values.name);
        return mistake === undefined ? {} : { name: mistake };
      }}
      send={(values) => add(values.name.trim())}
      texts={{
        button: "Continue",
        running: "Waiting…",
        failure: "No passkey was made. Try again.",
      }}
      onClose={onClose}
    >
      {(refusals) => (
        <Field
          label="Name"
          name="name"
          hint="Such as laptop or phone"
          value={name}
          onChange={setName}
          refusal={refusals.name}
        />
      )}
    </FormDialog>
  );
}
