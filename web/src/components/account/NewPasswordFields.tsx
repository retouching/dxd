import type { ReactElement } from "react";
import type { NewPassword, Refusals } from "@/account/password";
import { Field } from "@/components/account/Field";

interface NewPasswordFieldsProps {
  value: NewPassword;
  onChange: (change: Partial<NewPassword>) => void;
  refusals: Refusals<NewPassword>;
}

export function NewPasswordFields({
  value,
  onChange,
  refusals,
}: NewPasswordFieldsProps): ReactElement {
  return (
    <>
      <Field
        label="Password"
        name="password"
        type="password"
        autoComplete="new-password"
        value={value.password}
        onChange={(password) => onChange({ password })}
        hint="At least 8 characters"
        refusal={refusals.password}
      />
      <Field
        label="Password again"
        name="again"
        type="password"
        autoComplete="new-password"
        value={value.again}
        onChange={(again) => onChange({ again })}
        refusal={refusals.again}
      />
    </>
  );
}
