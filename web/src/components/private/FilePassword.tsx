import type { VNode } from "preact";
import { useLayoutEffect, useRef, useState } from "preact/hooks";
import { CheckedForm } from "@/components/form/CheckedForm";
import { Field } from "@/components/form/Field";

interface FilePasswordProps {
  /** Opens the file, or rejects with an error whose message can be shown. */
  unlock: (password: string) => Promise<void>;
}

/** Asks for the password of a file. It takes the focus: the page has nothing else to do. */
export function FilePassword({ unlock }: FilePasswordProps): VNode {
  const [password, setPassword] = useState("");
  const field = useRef<HTMLInputElement>(null);

  useLayoutEffect(() => field.current?.focus(), []);

  return (
    <CheckedForm
      values={{ password }}
      check={(values) => (values.password ? {} : { password: "Enter the password." })}
      send={async (values) => {
        await unlock(values.password);
        return {};
      }}
      texts={{ button: "Unlock", running: "Unlocking…", failure: "It did not work." }}
    >
      {(refusals) => (
        <Field
          label="Password"
          name="password"
          type="password"
          autoComplete="off"
          value={password}
          onChange={setPassword}
          refusal={refusals.password}
          field={field}
        />
      )}
    </CheckedForm>
  );
}
