import type { VNode } from "preact";
import { useState } from "preact/hooks";
import type { AccountSettings } from "@/account/settings";
import type { Account } from "@/account/types";
import { Field } from "@/components/form/Field";
import { FormDialog } from "@/components/panel/FormDialog";

interface SudoDialogProps {
  account: Account;
  confirm: AccountSettings["confirm"];
  onConfirmed: () => void;
  onClose: () => void;
}

/** Asks who is there, before an action that matters. */
export function SudoDialog({
  account: { two_factor: hasCode, username },
  confirm,
  onConfirmed,
  onClose,
}: SudoDialogProps): VNode {
  const [secret, setSecret] = useState("");
  return (
    <FormDialog
      title="Confirm that it is you"
      text={
        <p>
          {hasCode
            ? "Enter the 6 digits that your app shows, or a recovery code."
            : `Enter the password of ${username}.`}{" "}
          The site does not ask again for 10 minutes.
        </p>
      }
      values={{ secret }}
      check={(values) =>
        values.secret ? {} : { secret: hasCode ? "Enter a code." : "Enter your password." }
      }
      send={async (values) => {
        await confirm(hasCode ? { code: values.secret } : { password: values.secret });
        onConfirmed();
      }}
      texts={{ button: "Confirm", running: "Checking…", failure: "It did not work. Try again." }}
      onClose={onClose}
    >
      {(refusals) => (
        <Field
          label={hasCode ? "Code" : "Your password"}
          name="sudo"
          type={hasCode ? "text" : "password"}
          autoComplete={hasCode ? "one-time-code" : "current-password"}
          value={secret}
          onChange={setSecret}
          refusal={refusals.secret}
        />
      )}
    </FormDialog>
  );
}
