/** What is wrong in each field of a form. */
export type Refusals<Values> = Partial<Record<keyof Values, string>>;

export interface NewPassword {
  password: string;
  /** The password, typed a second time. */
  again: string;
}

/** Applies the rules of the server before it does. */
export function checkNewPassword({ password, again }: NewPassword): Refusals<NewPassword> {
  return {
    ...([...password].length < 8 && { password: "Use at least 8 characters." }),
    ...(again !== password && { again: "The two passwords are different." }),
  };
}

/** What `ResetPassword` rejects with when the reset link does not work. */
export class ResetLinkError extends Error {
  constructor() {
    super("This reset link does not work.");
    this.name = "ResetLinkError";
  }
}

/** Gives a new password to the account of a reset link. It rejects with a ResetLinkError, with a CaptchaRequiredError, or with an error whose message can be shown. */
export type ResetPassword = (code: string, password: string) => Promise<void>;
