import { CaptchaRequiredError, type SolveCaptcha } from "@/upload/captcha";
import type { CaptchaConfig, Send } from "@/upload/types";

// Stands in for the server until the page calls the API. No file leaves the browser.

const SPEED = 24_000_000; // bytes per second
const TICK = 80;
const BLOCKED = /\.(exe|msi|bat|cmd|ps1|scr|jar)$/i;

interface FakeServer {
  send: Send;
  /** Allows the next uploads. */
  solveCaptcha: SolveCaptcha;
}

/** A server that asks for a captcha before the first upload, then every few ones. Without a captcha, it only stores. */
export function fakeServer(captcha: CaptchaConfig | null): FakeServer {
  let left = 0;
  return {
    send: async (...upload) => {
      if (captcha && left === 0) {
        throw new CaptchaRequiredError();
      }
      left -= 1;
      return await store(...upload);
    },
    solveCaptcha: () => {
      left = captcha?.uploads ?? 0;
      return Promise.resolve();
    },
  };
}

const store: Send = (file, options, progress, signal) =>
  new Promise((resolve, reject) => {
    const duration = Math.max(900, (file.size / SPEED) * 1000);
    const start = performance.now();
    const timer = setInterval(() => {
      const share = Math.min(1, (performance.now() - start) / duration);
      progress(Math.round(file.size * share));
      if (share < 1) {
        return;
      }
      clearInterval(timer);
      if (BLOCKED.test(file.name)) {
        reject(new Error("This site does not accept files of this type."));
        return;
      }
      const id = randomId();
      const extension = /\.[a-z0-9]+$/i.exec(file.name)?.[0].toLowerCase() ?? "";
      resolve({
        id,
        url:
          options.visibility === "private"
            ? `https://private.example.com/${id}`
            : `https://files.example.com/${id}${extension}`,
        size: file.size,
        visibility: options.visibility,
        expires_at: Math.round(Date.now() / 1000) + options.duration,
        deletion_url: `${window.location.origin}/delete#${randomId()}${randomId()}`,
      });
    }, TICK);
    signal.addEventListener("abort", () => {
      clearInterval(timer);
      reject(signal.reason);
    });
  });

function randomId(): string {
  return Array.from(crypto.getRandomValues(new Uint8Array(10)), (byte) =>
    (byte % 36).toString(36),
  ).join("");
}
