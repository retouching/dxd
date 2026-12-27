import { type ReactElement, type ReactNode, type Ref, useState } from "react";
import type { FieldRefusals, NewAccount } from "@/account/registration";
import { Field } from "@/components/account/Field";
import { SIZE } from "@/components/account/size";
import { buttonLook } from "@/components/buttonLook";

interface RegisterFormProps {
  form: Ref<HTMLFormElement>;
  running: boolean;
  refusals: FieldRefusals;
  /** What went wrong outside the fields. */
  problem: string | undefined;
  onSubmit: (account: NewAccount) => void;
  /** What comes between the fields and the button. */
  children: ReactNode;
}

export function RegisterForm({
  form,
  running,
  refusals,
  problem,
  onSubmit,
  children,
}: RegisterFormProps): ReactElement {
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [again, setAgain] = useState("");
  return (
    <form
      ref={form}
      noValidate
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit({ username, password, again });
      }}
      className="mt-3 grid gap-3"
    >
      <Field
        label="Username"
        name="username"
        autoComplete="username"
        value={username}
        onChange={setUsername}
        hint="3 to 32 letters, digits, - or _"
        refusal={refusals.username}
      />
      <Field
        label="Password"
        name="password"
        type="password"
        autoComplete="new-password"
        value={password}
        onChange={setPassword}
        hint="At least 8 characters"
        refusal={refusals.password}
      />
      <Field
        label="Password again"
        name="again"
        type="password"
        autoComplete="new-password"
        value={again}
        onChange={setAgain}
        refusal={refusals.again}
      />
      {children}
      <p role="alert" className="text-alert font-bold empty:hidden">
        {problem}
      </p>
      <button
        type="submit"
        aria-disabled={running}
        className={`${buttonLook("main")} pixel-16 ${SIZE}`}
      >
        <span className="w-even">{running ? "Creating…" : "Create the account"}</span>
      </button>
    </form>
  );
}
