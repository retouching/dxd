import { type ReactElement, type RefObject, useState } from "react";
import { Field } from "@/components/account/Field";
import { SIZE } from "@/components/account/size";
import { buttonLook } from "@/components/buttonLook";

const KINDS = {
  app: { label: "Code", hint: "The 6 digits that your app shows.", other: "Use a recovery code" },
  recovery: {
    label: "Recovery code",
    hint: "One of the 10 codes that you saved. Each one works once.",
    other: "Use a code of the app",
  },
} as const;

interface CodeFormProps {
  running: boolean;
  refusal: string | undefined;
  /** The field of the code. */
  field: RefObject<HTMLInputElement | null>;
  onSubmit: (code: string) => void;
}

/** The second step of a login, for an account with two-factor authentication. */
export function CodeForm({ running, refusal, field, onSubmit }: CodeFormProps): ReactElement {
  const [kind, setKind] = useState<keyof typeof KINDS>("app");
  const [sent, setSent] = useState(kind);
  const [code, setCode] = useState("");
  const { label, hint, other } = KINDS[kind];
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        setSent(kind);
        onSubmit(code);
      }}
      className="mt-3 grid gap-3"
    >
      <Field
        label={label}
        name="code"
        autoComplete="one-time-code"
        inputMode={kind === "app" ? "numeric" : "text"}
        hint={hint}
        value={code}
        onChange={setCode}
        refusal={sent === kind ? refusal : undefined}
        field={field}
      />
      <button
        type="submit"
        aria-disabled={running}
        className={`${buttonLook("main")} pixel-16 ${SIZE}`}
      >
        <span className="w-even">{running ? "Logging in…" : "Log in"}</span>
      </button>
      <button
        type="button"
        onClick={() => {
          setKind(kind === "app" ? "recovery" : "app");
          setCode("");
          field.current?.focus();
        }}
        className={`${buttonLook("other")} ${SIZE}`}
      >
        <span className="w-even">{other}</span>
      </button>
    </form>
  );
}
