/** What `Send` rejects with when somebody must solve a captcha before this upload. */
export class CaptchaRequiredError extends Error {
  constructor() {
    super("Solve the captcha first.");
    this.name = "CaptchaRequiredError";
  }
}

/** The widget of a provider. */
export interface CaptchaWidgetProps {
  /** Receives the token of a solved captcha, which works once. */
  onToken: (token: string) => void;
}

/** Sends the token of a captcha. It rejects with an error whose message can be shown. */
export type SolveCaptcha = (token: string) => Promise<void>;
