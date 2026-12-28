import type { RefObject } from "preact";
import { useRef, useState } from "preact/hooks";
import type { Refusals } from "@/account/password";
import { CaptchaRequiredError } from "@/captcha/required";
import { flushSync } from "@/library/flushSync";

type Attempt<Values> =
  | { status: "ready" | "running" }
  | { status: "refused"; fields: Refusals<Values>; problem?: string }
  /** A captcha comes first. The attempt starts again after it. */
  | { status: "captcha" };

export interface CheckedFormOptions<Values> {
  values: Values;
  /** Finds what the server would refuse. */
  check: (values: Values) => Refusals<Values>;
  /** Resolves with the fields that the server refused. The message of its other errors is shown. */
  send: (values: Values) => Promise<Refusals<Values>>;
  /** For an error without a message. */
  failure: string;
  /** The form stays on the page after it is sent. */
  stays?: boolean;
}

interface CheckedFormState<Values> {
  form: RefObject<HTMLFormElement | null>;
  running: boolean;
  /** What is wrong in each field. */
  refusals: Refusals<Values>;
  problem: string | undefined;
  captcha: boolean;
  start: () => Promise<void>;
  onSubmit: (event: SubmitEvent) => Promise<void>;
}

/** Checks the fields of a form before it sends them. The focus goes to the first field to correct. */
export function useCheckedForm<Values extends object>({
  values,
  check,
  send,
  failure,
  stays = false,
}: CheckedFormOptions<Values>): CheckedFormState<Values> {
  const [attempt, setAttempt] = useState<Attempt<Values>>({ status: "ready" });
  const form = useRef<HTMLFormElement>(null);
  const running = attempt.status === "running";

  function refuse(fields: Refusals<Values>): void {
    flushSync(() => setAttempt({ status: "refused", fields }));
    form.current?.querySelector<HTMLElement>("[aria-invalid=true]")?.focus();
  }

  function explain(error: unknown): void {
    if (error instanceof CaptchaRequiredError) {
      setAttempt({ status: "captcha" });
      return;
    }
    const problem = error instanceof Error ? error.message : failure;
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
      } else if (stays) {
        setAttempt({ status: "ready" });
      }
    } catch (error) {
      explain(error);
    }
  }

  return {
    form,
    running,
    refusals: attempt.status === "refused" ? attempt.fields : {},
    problem: attempt.status === "refused" ? attempt.problem : undefined,
    captcha: attempt.status === "captcha",
    start,
    onSubmit: async (event) => {
      event.preventDefault();
      await start();
    },
  };
}
