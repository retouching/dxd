import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { checkNewAccount, type NewAccount } from "@/account/registration";
import type { SiteAccount, SiteAccounts } from "@/admin/accounts";
import { Field } from "@/components/form/Field";
import { NewPasswordFields } from "@/components/form/NewPasswordFields";
import { ChoiceFields, type TypedChoices } from "@/components/panel/admin/accounts/ChoiceFields";
import { FormDialog } from "@/components/panel/FormDialog";
import { usePanel } from "@/components/panel/panelContext";
import { NO_SIZE, readSize, SIZE_MISTAKE } from "@/upload/size";

interface CreateAccountProps {
  create: SiteAccounts["create"];
  onCreated: (account: SiteAccount) => void;
  onClose: () => void;
}

export function CreateAccount({ create, onCreated, onClose }: CreateAccountProps): VNode {
  const { confirmed } = usePanel();
  const [values, setValues] = useState<NewAccount & TypedChoices>({
    username: "",
    password: "",
    again: "",
    role: "user",
    storage: NO_SIZE,
  });
  const change = (part: Partial<typeof values>): void =>
    setValues((previous) => ({ ...previous, ...part }));
  return (
    <FormDialog
      title="Create an account"
      values={values}
      check={(typed) => ({
        ...checkNewAccount(typed),
        ...(readSize(typed.storage) === undefined && { storage: SIZE_MISTAKE }),
      })}
      send={async ({ username, password, role, storage }) => {
        const account = { username, password, role, storage_limit: readSize(storage) ?? null };
        onCreated(await confirmed(() => create(account)));
      }}
      texts={{ button: "Create", running: "Creating…", failure: "The account was not created." }}
      onClose={onClose}
    >
      {(refusals) => (
        <>
          <Field
            label="Username"
            name="username"
            autoComplete="off"
            value={values.username}
            onChange={(username) => change({ username })}
            hint="3 to 32 letters, digits, - or _"
            refusal={refusals.username}
          />
          <NewPasswordFields value={values} onChange={change} refusals={refusals} />
          <ChoiceFields value={values} onChange={change} refusals={refusals} />
        </>
      )}
    </FormDialog>
  );
}
