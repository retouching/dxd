import type { CaptchaConfig } from "@/upload/types";

interface WidgetSettings {
  sitekey: string;
  theme: "light";
  size: "normal" | "compact";
  /** Receives the token of a solved captcha. */
  callback: (token: string) => void;
}

/** What the scripts of Turnstile and hCaptcha have in common. */
export interface CaptchaScript {
  render: (container: HTMLElement, settings: WidgetSettings) => string | null | undefined;
  remove: (widget: string) => void;
}

declare global {
  interface Window {
    turnstile?: CaptchaScript;
    hcaptcha?: CaptchaScript;
    /** The script of the provider calls it once it is ready. */
    onCaptchaReady?: () => void;
  }
}

type Provider = CaptchaConfig["provider"];

export const HOSTS: Readonly<Record<Provider, string>> = {
  turnstile: "challenges.cloudflare.com",
  hcaptcha: "hcaptcha.com",
};

const SCRIPTS: Readonly<Record<Provider, string>> = {
  turnstile: "https://challenges.cloudflare.com/turnstile/v0/api.js",
  hcaptcha: "https://js.hcaptcha.com/1/api.js",
};

/** The only script of another site. It loads when a captcha has to be shown, never before. */
export function loadCaptcha(provider: Provider): Promise<CaptchaScript> {
  return new Promise((resolve, reject) => {
    const loaded = window[provider];
    if (loaded) {
      resolve(loaded);
      return;
    }
    const script = document.createElement("script");
    const fail = (): void => {
      script.remove();
      reject(new Error(`${HOSTS[provider]} did not answer`));
    };
    window.onCaptchaReady = () => {
      const ready = window[provider];
      if (ready) {
        resolve(ready);
      } else {
        fail();
      }
    };
    script.addEventListener("error", fail);
    script.src = `${SCRIPTS[provider]}?render=explicit&onload=onCaptchaReady`;
    document.head.append(script);
  });
}
