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
