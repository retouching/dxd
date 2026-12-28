import { fireEvent, render, screen, waitFor } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { CaptchaScript } from "@/captcha/provider";
import { CaptchaWidget } from "@/components/CaptchaWidget";
import type { CaptchaConfig } from "@/upload/types";

const TURNSTILE: CaptchaConfig = { provider: "turnstile", site_key: "site key", uploads: 10 };
const HCAPTCHA: CaptchaConfig = { ...TURNSTILE, provider: "hcaptcha" };

const draw = vi.fn<CaptchaScript["render"]>();
const remove = vi.fn<CaptchaScript["remove"]>();

function script(): HTMLScriptElement | null {
  return document.head.querySelector("script");
}

/** Does what the script of the provider does once it is there. */
function finishLoading(provider: CaptchaConfig["provider"]): void {
  draw.mockReturnValue("widget");
  window[provider] = { render: draw, remove };
  window.onCaptchaReady?.();
}

afterEach(() => {
  delete window.turnstile;
  delete window.hcaptcha;
  script()?.remove();
});

describe("CaptchaWidget", () => {
  it.each([
    [TURNSTILE, "https://challenges.cloudflare.com/turnstile/v0/api.js"],
    [HCAPTCHA, "https://js.hcaptcha.com/1/api.js"],
  ])("loads the script of the provider, and gives its token", async (config, address) => {
    const onToken = vi.fn<(token: string) => void>();
    const { unmount } = render(<CaptchaWidget config={config} onToken={onToken} />);
    expect(script()?.src).toBe(`${address}?render=explicit&onload=onCaptchaReady`);
    finishLoading(config.provider);
    await waitFor(() => expect(draw).toHaveBeenCalledOnce());
    const settings = draw.mock.calls[0]?.[1];
    expect(settings).toMatchObject({ sitekey: "site key", theme: "light" });
    settings?.callback("the token");
    expect(onToken).toHaveBeenCalledExactlyOnceWith("the token");
    unmount();
    await waitFor(() => expect(remove).toHaveBeenCalledExactlyOnceWith("widget"));
  });

  it.each([
    [320, "normal"],
    [252, "compact"],
  ])("fits in %i pixels", async (width, size) => {
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(width);
    finishLoading("turnstile");
    render(<CaptchaWidget config={TURNSTILE} onToken={vi.fn()} />);
    await waitFor(() => expect(draw.mock.calls[0]?.[1].size).toBe(size));
    expect(script()).toBeNull(); // it is already there
  });

  it("says when the script does not load, and tries again", async () => {
    render(<CaptchaWidget config={TURNSTILE} onToken={vi.fn()} />);
    fireEvent.error(script() ?? document.body);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The captcha did not load. This browser may block challenges.cloudflare.com.",
    );
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    finishLoading("turnstile");
    await waitFor(() => expect(draw).toHaveBeenCalledOnce());
  });
});
