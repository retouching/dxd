import type { ReactElement } from "react";
import type { Refusals } from "@/account/password";
import type { AccountChoices } from "@/admin/accounts";
import { SelectField } from "@/components/form/SelectField";
import { SizeField } from "@/components/form/SizeField";
import type { TypedSize } from "@/upload/size";

/** The choices of a form, before the size is read. */
export interface TypedChoices {
  role: AccountChoices["role"];
  storage: TypedSize;
}

interface ChoiceFieldsProps {
  value: TypedChoices;
  onChange: (change: Partial<TypedChoices>) => void;
  refusals: Refusals<TypedChoices>;
}

/** The role and the storage of an account. */
export function ChoiceFields({ value, onChange, refusals }: ChoiceFieldsProps): ReactElement {
  return (
    <>
      <SelectField
        label="Role"
        choices={[
          { value: "user", label: "User" },
          { value: "admin", label: "Admin" },
        ]}
        value={value.role}
        onChange={(role) => onChange({ role })}
      />
      <SizeField
        label="Storage"
        name="storage"
        empty={value.role === "admin" ? "no limit" : "the limit of the site"}
        value={value.storage}
        onChange={(storage) => onChange({ storage })}
        refusal={refusals.storage}
      />
    </>
  );
}
