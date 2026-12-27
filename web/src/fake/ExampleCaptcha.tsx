import { type ReactElement, useEffect, useEffectEvent, useState } from "react";
import type { CaptchaWidgetProps } from "@/upload/captcha";

/** Stands in for the widget of the provider, at its size. It accepts everyone. */
export function ExampleCaptcha({ onToken }: CaptchaWidgetProps): ReactElement {
  const [checking, setChecking] = useState(false);
  const accept = useEffectEvent(() => onToken("example"));
  useEffect(() => {
    if (!checking) {
      return;
    }
    const timer = setTimeout(accept, 700);
    return () => clearTimeout(timer);
  }, [checking]);
  return (
    <label className="border-ink flex h-[65px] w-[300px] max-w-full items-center gap-3 border-2 bg-white px-4">
      <input
        type="checkbox"
        checked={checking}
        onChange={() => setChecking(true)}
        className="accent-accent size-6"
      />
      {checking ? "Checking" : "I am human"}
      <span className="ml-auto">Example</span>
    </label>
  );
}
