import type { ComponentChildren, VNode } from "preact";
import type { Refusals } from "@/account/password";
import type { SolveCaptcha } from "@/captcha/required";
import { buttonLook } from "@/components/buttonLook";
import { CaptchaStep } from "@/components/CaptchaStep";
import { SIZE } from "@/components/form/size";
import { type CheckedFormOptions, useCheckedForm } from "@/components/form/useCheckedForm";
import type { CaptchaConfig } from "@/upload/types";

interface CheckedFormProps<Values>
  extends Pick<CheckedFormOptions<Values>, "values" | "check" | "send"> {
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
  /** The button that has the focus first in a window, in the place of the first field. "cancel" is for what cannot be restored. */
  first?: "send" | "cancel" | undefined;
  /** The fields, with what is wrong in each one. */
  children: (refusals: Refusals<Values>) => ComponentChildren;
}

/** A form that checks its fields before it sends them, and asks for a captcha when the server needs one. */
export function CheckedForm<Values extends object>({
  values,
  check,
  send,
  captcha,
  texts,
  onCancel,
  first,
  children,
}: CheckedFormProps<Values>): VNode {
  const attempt = useCheckedForm({ values, check, send, failure: texts.failure });
  return (
    <form ref={attempt.form} noValidate onSubmit={attempt.onSubmit} className="mt-3 grid gap-3">
      {children(attempt.refusals)}
      {captcha?.config && attempt.captcha && (
        <CaptchaStep config={captcha.config} solve={captcha.solve} onSolved={attempt.start}>
          <b>{captcha.text}</b>
        </CaptchaStep>
      )}
      <p role="alert" className="text-alert font-bold empty:hidden">
        {attempt.problem}
      </p>
      <div className={onCancel && "grid grid-cols-[1fr_auto] gap-2"}>
        <button
          type="submit"
          data-first={first === "send" || undefined}
          aria-disabled={attempt.running}
          className={`${buttonLook("main")} pixel-16 w-full ${SIZE}`}
        >
          <span className="w-even">{attempt.running ? texts.running : texts.button}</span>
        </button>
        {onCancel && (
          <button
            type="button"
            onClick={onCancel}
            data-first={first === "cancel" || undefined}
            className={`${buttonLook("other")} pixel-16 ${SIZE}`}
          >
            <span className="w-even">Cancel</span>
          </button>
        )}
      </div>
    </form>
  );
}
