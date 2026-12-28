import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { FigurePage } from "@/components/FigurePage";
import { CheckedForm } from "@/components/form/CheckedForm";
import { Field } from "@/components/form/Field";
import type { Mascot } from "@/mascots";

interface AlbumPasswordProps {
  mascot: Mascot;
  /** Opens the album, or rejects with an error whose message can be shown. */
  unlock: (password: string) => Promise<void>;
}

export function AlbumPassword({ mascot, unlock }: AlbumPasswordProps): VNode {
  const [password, setPassword] = useState("");
  return (
    <FigurePage mascot={mascot} title="This album is private">
      <p className="mt-2">Enter the password that came with the link.</p>
      <CheckedForm
        values={{ password }}
        check={(values) => (values.password ? {} : { password: "Enter the password." })}
        send={async (values) => {
          await unlock(values.password);
          return {};
        }}
        texts={{ button: "Open the album", running: "Opening…", failure: "It did not work." }}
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
          />
        )}
      </CheckedForm>
    </FigurePage>
  );
}
