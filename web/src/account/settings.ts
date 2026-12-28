/** What an account can change about itself. Every function rejects with an error whose message can be shown, or with a SudoRequiredError. */
export interface AccountSettings {
  /** Confirms who is there, for 10 minutes. It takes a code with two-factor login, and the password without it. */
  confirm: (secret: { code: string } | { password: string }) => Promise<void>;
  /** Also closes the other sessions. */
  changePassword: (password: string) => Promise<void>;

  setUpTwoFactor: () => Promise<TwoFactorSetup>;
  /** Turns two-factor login on with a code of the app, and returns the recovery codes. */
  confirmTwoFactor: (code: string) => Promise<readonly string[]>;
  renewRecoveryCodes: () => Promise<readonly string[]>;
  turnOffTwoFactor: () => Promise<void>;

  passkeys: (signal: AbortSignal) => Promise<readonly Passkey[]>;
  /** Asks the browser for a new passkey, and gives it this name. */
  addPasskey: (name: string) => Promise<void>;
  renamePasskey: (id: string, name: string) => Promise<void>;
  removePasskey: (id: string) => Promise<void>;

  /** The current API key. Rejects without one. */
  readKey: () => Promise<ApiKey>;
  /** The current API key, which is created first if the account has none. */
  ensureKey: () => Promise<ApiKey>;
  /** A new API key. The current one stops working. */
  replaceKey: () => Promise<ApiKey>;
  revokeKey: () => Promise<void>;

  deleteFiles: () => Promise<void>;
  deleteAccount: () => Promise<void>;
}

export interface TwoFactorSetup {
  secret: string;
  /** The address that a QR code holds for the app. */
  url: string;
}

export interface Passkey {
  id: string;
  name: string;
  created_at: number;
  last_used_at: number | null;
}

export interface ApiKey {
  key: string;
  /** Where a program sends its files with this key. */
  url: string;
}

/** The server wants to know who is there before this action. */
export class SudoRequiredError extends Error {
  constructor() {
    super("Confirm that it is you first.");
    this.name = "SudoRequiredError";
  }
}

export const MOST_PASSKEYS = 20;

export function checkPasskeyName(name: string): string | undefined {
  if (name.trim() === "") {
    return "Enter a name.";
  }
  return [...name].length > 64 ? "Use at most 64 characters." : undefined;
}
