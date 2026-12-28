import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { Field } from "@/components/form/Field";
import { FormDialog } from "@/components/panel/FormDialog";
import { PASSWORD_LENGTH } from "@/upload/options";

interface PasswordDialogProps {
  title: string;
  text: string;
  /** A new password follows the rules of the server. A current one only has to be right. */
  kind: "new" | "current";
  button: string;
  running: string;
  send: (password: string) => Promise<void>;
  onClose: () => void;
}

/** Asks for the password of a file or of an album. */
export function PasswordDialog({
  title,
  text,
  kind,
  button,
  running,
  send,
  onClose,
}: PasswordDialogProps): VNode {
  const [password, setPassword] = useState("");
  const shortest = kind === "new" ? PASSWORD_LENGTH : 1;
  return (
    <FormDialog
      title={title}
      text={<p>{text}</p>}
      values={{ password }}
      check={(values) =>
        [...values.password].length < shortest
          ? {
              password:
                kind === "new" ? `Use at least ${shortest} characters.` : "Enter the password.",
            }
          : {}
      }
      send={(values) => send(values.password)}
      texts={{ button, running, failure: "It did not work. Try again." }}
      onClose={onClose}
    >
      {(refusals) => (
        <Field
          label="Password"
          name="password"
          type="password"
          autoComplete={kind === "new" ? "new-password" : "off"}
          {...(kind === "new" && { hint: `At least ${shortest} characters` })}
          value={password}
          onChange={setPassword}
          refusal={refusals.password}
        />
      )}
    </FormDialog>
  );
}
