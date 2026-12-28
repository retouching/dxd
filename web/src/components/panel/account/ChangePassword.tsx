import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { checkNewPassword, type NewPassword } from "@/account/password";
import { NewPasswordFields } from "@/components/form/NewPasswordFields";
import { FormDialog } from "@/components/panel/FormDialog";

interface ChangePasswordProps {
  changePassword: (password: string) => Promise<void>;
  onChanged: () => void;
  onClose: () => void;
}

export function ChangePassword({ changePassword, onChanged, onClose }: ChangePasswordProps): VNode {
  const [password, setPassword] = useState<NewPassword>({ password: "", again: "" });
  return (
    <FormDialog
      title="Change your password"
      text={<p>Your other devices have to log in again.</p>}
      values={password}
      check={checkNewPassword}
      send={async (values) => {
        await changePassword(values.password);
        onChanged();
      }}
      texts={{
        button: "Change it",
        running: "Changing…",
        failure: "The password was not changed.",
      }}
      onClose={onClose}
    >
      {(refusals) => (
        <NewPasswordFields
          value={password}
          onChange={(part) => setPassword((previous) => ({ ...previous, ...part }))}
          refusals={refusals}
        />
      )}
    </FormDialog>
  );
}
