import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { checkUsername } from "@/account/registration";
import type { AccountChoices, SiteAccount } from "@/admin/accounts";
import { Field } from "@/components/form/Field";
import { ChoiceFields, type TypedChoices } from "@/components/panel/admin/accounts/ChoiceFields";
import { FormDialog } from "@/components/panel/FormDialog";
import { readSize, SIZE_MISTAKE, writeSize } from "@/upload/size";

interface EditAccountProps {
  account: SiteAccount;
  change: (choices: AccountChoices) => Promise<void>;
  onClose: () => void;
}

export function EditAccount({ account, change, onClose }: EditAccountProps): VNode {
  const limit = account.storage_limit;
  const [values, setValues] = useState<TypedChoices & { username: string }>({
    username: account.username,
    role: account.role === "user" ? "user" : "admin",
    storage: writeSize(limit),
  });
  const set = (part: Partial<typeof values>): void =>
    setValues((previous) => ({ ...previous, ...part }));
  return (
    <FormDialog
      title="Edit the account"
      values={values}
      check={({ username, storage }) => ({
        ...checkUsername(username),
        ...(readSize(storage, limit) === undefined && { storage: SIZE_MISTAKE }),
      })}
      send={({ username, role, storage }) =>
        change({ username, role, storage_limit: readSize(storage, limit) ?? null })
      }
      texts={{ button: "Save", running: "Saving…", failure: "The account did not change." }}
      onClose={onClose}
    >
      {(refusals) => (
        <>
          <Field
            label="Username"
            name="username"
            autoComplete="off"
            value={values.username}
            onChange={(username) => set({ username })}
            hint="3 to 32 letters, digits, - or _"
            refusal={refusals.username}
          />
          <ChoiceFields value={values} onChange={set} refusals={refusals} />
        </>
      )}
    </FormDialog>
  );
}
