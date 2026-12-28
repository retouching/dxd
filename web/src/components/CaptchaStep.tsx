import type { ComponentChildren, VNode } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import type { SolveCaptcha } from "@/captcha/required";
import { CaptchaWidget } from "@/components/CaptchaWidget";
import type { CaptchaConfig } from "@/upload/types";

interface CaptchaStepProps {
  config: CaptchaConfig;
  solve: SolveCaptcha;
  onSolved: () => void;
  /** Why there is a captcha. */
  children: ComponentChildren;
}

/** Holds the captcha while an action waits for it. */
export function CaptchaStep({ config, solve, onSolved, children }: CaptchaStepProps): VNode {
  const section = useRef<HTMLElement>(null);
  const [refusals, setRefusals] = useState<readonly string[]>([]);
  useEffect(() => {
    section.current?.scrollIntoView({ block: "nearest" });
  }, []);

  async function send(token: string): Promise<void> {
    try {
      await solve(token);
      onSolved();
    } catch (error) {
      const reason = error instanceof Error ? error.message : "The captcha was not checked.";
      setRefusals((previous) => [...previous, reason]);
    }
  }

  return (
    <section
      ref={section}
      aria-label="Captcha"
      className="border-ink mt-5 border-t-2 border-dotted pt-3"
    >
      <p>{children}</p>
      {/* The widgets are 300 pixels wide, 8 more than the text on a phone of 360. A refused token needs a new widget. */}
      <div className="mt-3 min-[360px]:max-[368px]:-mx-1">
        <CaptchaWidget key={refusals.length} config={config} onToken={send} />
      </div>
      <p role="alert" className="text-alert mt-2 font-bold empty:hidden">
        {refusals.at(-1)}
      </p>
    </section>
  );
}
