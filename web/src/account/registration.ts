export interface Registration {
  username: string;
  password: string;
  /** The code of an invite, or an empty text. */
  invite: string;
}

/** Why the server does not create an account, when trying again changes nothing. */
export const REGISTRATION_REFUSALS = [
  "username_taken",
  "link_invalid",
  "registration_closed",
] as const;

export class RegistrationError extends Error {
  readonly reason: (typeof REGISTRATION_REFUSALS)[number];

  constructor(reason: RegistrationError["reason"]) {
    super("The account was not created.");
    this.name = "RegistrationError";
    this.reason = reason;
  }
}

/** Creates an account. It rejects with a RegistrationError, with a CaptchaRequiredError, or with an error whose message can be shown. */
export type Register = (registration: Registration) => Promise<void>;

export interface NewAccount {
  username: string;
  password: string;
  /** The password, typed a second time. */
  again: string;
}

/** What is wrong in each field. */
export type FieldRefusals = Partial<Record<keyof NewAccount, string>>;

/** Applies the rules of the server before it does. */
export function checkNewAccount({ username, password, again }: NewAccount): FieldRefusals {
  return {
    ...(!/^[A-Za-z0-9_-]{3,32}$/.test(username) && {
      username: "Use 3 to 32 letters without accents, digits, - or _.",
    }),
    ...([...password].length < 8 && { password: "Use at least 8 characters." }),
    ...(again !== password && { again: "The two passwords are different." }),
  };
}
