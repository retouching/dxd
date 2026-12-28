import { type ReactElement, useState } from "react";
import { checkUsername } from "@/account/registration";
import type { AccountChoices, SiteAccount } from "@/admin/accounts";
import { Field } from "@/components/form/Field";
import { ChoiceFields, type TypedChoices } from "@/components/panel/admin/accounts/ChoiceFields";
import { FormDialog } from "@/components/panel/FormDialog";
import { SIZE_MISTAKE, sizeOf, writeSize } from "@/upload/size";

interface EditAccountProps {
  account: SiteAccount;
  change: (choices: AccountChoices) => Promise<void>;
  onClose: () => void;
}

export function EditAccount({ account, change, onClose }: EditAccountProps): ReactElement {
  const limit = account.storage_limit;
  const [values, setValues] = useState<TypedChoices & { username: string }>({
    username: account.username,
    role: account.role === "user" ? "user" : "admin",
    storage: limit === null ? "" : writeSize(limit),
  });
  const set = (part: Partial<typeof values>): void =>
    setValues((previous) => ({ ...previous, ...part }));
  return (
    <FormDialog
      title="Edit the account"
      values={values}
      check={({ username, storage }) => ({
        ...checkUsername(username),
        ...(sizeOf(storage) === undefined && { storage: SIZE_MISTAKE }),
      })}
      send={({ username, role, storage }) =>
        change({ username, role, storage_limit: sizeOf(storage) ?? null })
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
