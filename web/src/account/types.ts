import type { Limits } from "@/upload/types";

/** Who is logged in with this browser. */
export interface Account {
  username: string;
  role: "user" | "admin" | "root";
  /** Whether a login needs a code after the password. */
  two_factor: boolean;
  storage: { used: number; limit: number | null };
  limits: Limits;
  /** The key of ShareX and other programs, if the account has one. */
  api_key: { created_at: number } | null;
}

/** What comes after the username and the password: nothing, or a code when the account has two-factor authentication. */
export type LogInStep = { name: "done" } | { name: "code"; challenge: string };

/** Every function rejects with an error whose message can be shown. The first steps can also reject with a CaptchaRequiredError. */
export interface LogIn {
  withPassword: (username: string, password: string) => Promise<LogInStep>;
  /** Ends the login with a code of the app, or a recovery code. It rejects with a LogInExpiredError after 5 minutes. */
  withCode: (challenge: string, code: string) => Promise<void>;
  withPasskey: () => Promise<void>;
}

/** Too much time passed since the password. */
export class LogInExpiredError extends Error {
  constructor() {
    super("The login took too long. Enter your password again.");
    this.name = "LogInExpiredError";
  }
}
