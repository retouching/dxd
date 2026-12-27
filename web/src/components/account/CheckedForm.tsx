import { type ReactElement, type ReactNode, useRef, useState } from "react";
import { flushSync } from "react-dom";
import type { Refusals } from "@/account/password";
import { CaptchaRequiredError, type SolveCaptcha } from "@/captcha/required";
import { SIZE } from "@/components/account/size";
import { buttonLook } from "@/components/buttonLook";
import { CaptchaStep } from "@/components/CaptchaStep";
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
  captcha: CaptchaConfig | null;
  solveCaptcha: SolveCaptcha;
  texts: {
    button: string;
    running: string;
    captcha: string;
    /** For an error without a message. */
    failure: string;
  };
  /** The fields, with what is wrong in each one. */
  children: (refusals: Refusals<Values>) => ReactNode;
}

/** A form that checks its fields before it sends them, and asks for a captcha when the server needs one. */
export function CheckedForm<Values extends object>({
  values,
  check,
  send,
  captcha,
  solveCaptcha,
  texts,
  children,
}: CheckedFormProps<Values>): ReactElement {
  const [attempt, setAttempt] = useState<Attempt<Values>>({ status: "ready" });
  const form = useRef<HTMLFormElement>(null);
  const running = attempt.status === "running";

  /** The focus goes to the first field to correct. */
  function refuse(fields: Refusals<Values>): void {
    flushSync(() => setAttempt({ status: "refused", fields }));
    form.current?.querySelector<HTMLInputElement>("[aria-invalid=true]")?.focus();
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
      {captcha && attempt.status === "captcha" && (
        <CaptchaStep config={captcha} solve={solveCaptcha} onSolved={start}>
          <b>{texts.captcha}</b>
        </CaptchaStep>
      )}
      <p role="alert" className="text-alert font-bold empty:hidden">
        {attempt.status === "refused" && attempt.problem}
      </p>
      <button
        type="submit"
        aria-disabled={running}
        className={`${buttonLook("main")} pixel-16 ${SIZE}`}
      >
        <span className="w-even">{running ? texts.running : texts.button}</span>
      </button>
    </form>
  );
}
