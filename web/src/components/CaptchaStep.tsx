import { type ComponentType, type ReactElement, useEffect, useRef, useState } from "react";
import type { CaptchaWidgetProps, SolveCaptcha } from "@/upload/captcha";

interface CaptchaStepProps {
  Widget: ComponentType<CaptchaWidgetProps>;
  /** How many files one captcha allows. */
  uploads: number;
  solve: SolveCaptcha;
  onSolved: () => void;
}

/** Holds the captcha while the files wait for it. */
export function CaptchaStep({ Widget, uploads, solve, onSolved }: CaptchaStepProps): ReactElement {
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
      <p>
        <b>Solve the captcha to start the upload.</b> It is enough for{" "}
        {uploads === 1 ? "1 file" : `${uploads} files`}.
      </p>
      {/* The widgets are 300 pixels wide, 8 more than the text on a phone of 360. A refused token needs a new widget. */}
      <div className="mt-3 max-[368px]:-mx-1">
        <Widget key={refusals.length} onToken={send} />
      </div>
      <p role="alert" className="text-alert mt-2 font-bold empty:hidden">
        {refusals.at(-1)}
      </p>
    </section>
  );
}
