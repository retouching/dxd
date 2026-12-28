import type { VNode } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { HOSTS, loadCaptcha } from "@/captcha/provider";
import { SmallButton } from "@/components/SmallButton";
import { useLatest } from "@/library/useLatest";
import type { CaptchaConfig } from "@/upload/types";

const NORMAL_WIDTH = 300;

interface CaptchaWidgetProps {
  config: CaptchaConfig;
  /** Receives the token of a solved captcha, which works once. */
  onToken: (token: string) => void;
}

/** The widget of the provider, or what to do when it does not load. */
export function CaptchaWidget({ config, onToken }: CaptchaWidgetProps): VNode {
  const [failed, setFailed] = useState(false);
  if (!failed) {
    return <Widget config={config} onToken={onToken} onFail={() => setFailed(true)} />;
  }
  return (
    <div className="grid justify-items-start gap-2">
      <p role="alert" className="text-alert font-bold">
        The captcha did not load. This browser may block {HOSTS[config.provider]}.
      </p>
      <SmallButton label="Try again" onClick={() => setFailed(false)} />
    </div>
  );
}

interface WidgetProps extends CaptchaWidgetProps {
  onFail: () => void;
}

function Widget({ config, onToken, onFail }: WidgetProps): VNode {
  const { provider, site_key: sitekey } = config;
  const place = useRef<HTMLDivElement>(null);
  const accept = useLatest(onToken);
  const fail = useLatest(onFail);

  useEffect(() => {
    let left = false;
    let remove = (): void => undefined;
    loadCaptcha(provider).then(
      (script) => {
        const container = place.current;
        if (left || !container) {
          return;
        }
        const widget = script.render(container, {
          sitekey,
          theme: "light",
          size: container.clientWidth < NORMAL_WIDTH ? "compact" : "normal",
          callback: (token) => accept(token),
        });
        remove = () => {
          if (widget) {
            script.remove(widget);
          }
        };
      },
      () => {
        if (!left) {
          fail();
        }
      },
    );
    return () => {
      left = true;
      remove();
    };
  }, [provider, sitekey, accept, fail]);

  // The height of the widget, compact or normal, so nothing moves when it comes.
  return (
    <div className="@container">
      <div ref={place} className="min-h-36 @min-[300px]:min-h-[65px]" />
    </div>
  );
}
