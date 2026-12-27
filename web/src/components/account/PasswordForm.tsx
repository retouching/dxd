import type { ReactElement, ReactNode, Ref } from "react";
import { Field } from "@/components/account/Field";
import { SIZE } from "@/components/account/size";
import { buttonLook } from "@/components/buttonLook";

interface PasswordFormProps {
  username: string;
  password: string;
  onUsername: (username: string) => void;
  onPassword: (password: string) => void;
  running: boolean;
  refusal: string | undefined;
  /** The field of the password. */
  field: Ref<HTMLInputElement>;
  onSubmit: () => void;
  /** Missing when the browser has no passkeys. */
  onPasskey: (() => void) | undefined;
  /** What comes between the password and the buttons. */
  children: ReactNode;
}

export function PasswordForm({
  username,
  password,
  onUsername,
  onPassword,
  running,
  refusal,
  field,
  onSubmit,
  onPasskey,
  children,
}: PasswordFormProps): ReactElement {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        onSubmit();
      }}
      className="mt-3 grid gap-3"
    >
      <Field
        label="Username"
        name="username"
        autoComplete="username"
        value={username}
        onChange={onUsername}
      />
      <Field
        label="Password"
        name="password"
        type="password"
        autoComplete="current-password"
        value={password}
        onChange={onPassword}
        refusal={refusal}
        field={field}
      />
      {children}
      <button
        type="submit"
        aria-disabled={running}
        className={`${buttonLook("main")} pixel-16 ${SIZE}`}
      >
        <span className="w-even">{running ? "Logging in…" : "Log in"}</span>
      </button>
      {onPasskey && (
        <button
          type="button"
          onClick={onPasskey}
          aria-disabled={running}
          className={`${buttonLook("other")} ${SIZE}`}
        >
          <span className="w-even">Use a passkey</span>
        </button>
      )}
    </form>
  );
}
