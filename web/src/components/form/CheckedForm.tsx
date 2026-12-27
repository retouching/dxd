import { type ReactElement, type ReactNode, useRef, useState } from "react";
import { flushSync } from "react-dom";
import type { Refusals } from "@/account/password";
import { CaptchaRequiredError, type SolveCaptcha } from "@/captcha/required";
import { buttonLook } from "@/components/buttonLook";
import { CaptchaStep } from "@/components/CaptchaStep";
import { SIZE } from "@/components/form/size";
import type { CaptchaConfig } from "@/upload/types";

type Attempt<Values> =
  | { status: "ready" | "running" }
  | { status: "refused"; fields: Refusals<Values>; problem?: string }
  /** A captcha comes first. The attempt starts again after it. */
  | { status: "captcha" };

interface CheckedFormProps<Values> {
  values: Values;
  /** Finds what the server would refuse. */
  check: (values: Values) => Refusals<Values>;
  /** Resolves with the fields that the server refused. The message of its other errors is shown. */
  send: (values: Values) => Promise<Refusals<Values>>;
  /** For an action that can need a captcha. */
  captcha?: {
    config: CaptchaConfig | null;
    solve: SolveCaptcha;
    text: string;
  };
  texts: {
    button: string;
    running: string;
    /** For an error without a message. */
    failure: string;
  };
  /** Adds a button that leaves the form. */
  onCancel?: () => void;
  /** Gives the focus to this button first, before something that cannot be restored. */
  cautious?: boolean;
  /** The fields, with what is wrong in each one. */
  children: (refusals: Refusals<Values>) => ReactNode;
}

/** A form that checks its fields before it sends them, and asks for a captcha when the server needs one. */
export function CheckedForm<Values extends object>({
  values,
  check,
  send,
  captcha,
  texts,
  onCancel,
  cautious = false,
  children,
}: CheckedFormProps<Values>): ReactElement {
  const [attempt, setAttempt] = useState<Attempt<Values>>({ status: "ready" });
  const form = useRef<HTMLFormElement>(null);
  const running = attempt.status === "running";

  /** The focus goes to the first field to correct. */
  function refuse(fields: Refusals<Values>): void {
    flushSync(() => setAttempt({ status: "refused", fields }));
    form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }

  function explain(error: unknown): void {
    if (error instanceof CaptchaRequiredError) {
      setAttempt({ status: "captcha" });
      return;
    }
    const problem = error instanceof Error ? error.message : texts.failure;
    setAttempt({ status: "refused", fields: {}, problem });
  }

  async function start(): Promise<void> {
    if (running) {
      return;
    }
    const mistakes = check(values);
    if (Object.keys(mistakes).length > 0) {
      refuse(mistakes);
      return;
    }
    setAttempt({ status: "running" });
    try {
      const refusals = await send(values);
      if (Object.keys(refusals).length > 0) {
        refuse(refusals);
      }
    } catch (error) {
      explain(error);
    }
  }

  return (
    <form
      ref={form}
      noValidate
      onSubmit={async (event) => {
        event.preventDefault();
        await start();
      }}
      className="mt-3 grid gap-3"
    >
      {children(attempt.status === "refused" ? attempt.fields : {})}
      {captcha?.config && attempt.status === "captcha" && (
        <CaptchaStep config={captcha.config} solve={captcha.solve} onSolved={start}>
          <b>{captcha.text}</b>
        </CaptchaStep>
      )}
      <p role="alert" className="text-alert font-bold empty:hidden">
        {attempt.status === "refused" && attempt.problem}
      </p>
      <div className={onCancel && "grid grid-cols-[1fr_auto] gap-2"}>
        <button
          type="submit"
          aria-disabled={running}
          className={`${buttonLook("main")} pixel-16 w-full ${SIZE}`}
        >
          <span className="w-even">{running ? texts.running : texts.button}</span>
        </button>
        {onCancel && (
          <button
            type="button"
            onClick={onCancel}
            data-first={cautious || undefined}
            className={`${buttonLook("other")} pixel-16 ${SIZE}`}
          >
            <span className="w-even">Cancel</span>
          </button>
        )}
      </div>
    </form>
  );
}
