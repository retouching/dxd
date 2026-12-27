import { type ReactElement, useRef, useState } from "react";
import { flushSync } from "react-dom";
import {
  checkNewAccount,
  type FieldRefusals,
  type NewAccount,
  type Register as RegisterAccount,
  RegistrationError,
} from "@/account/registration";
import type { LogIn } from "@/account/types";
import { CaptchaRequiredError, type SolveCaptcha } from "@/captcha/required";
import { PanelLinks } from "@/components/account/PanelLinks";
import { RegisterForm } from "@/components/account/RegisterForm";
import { type Notice, RegisterNotice } from "@/components/account/RegisterNotice";
import { CaptchaStep } from "@/components/CaptchaStep";
import { FigurePage } from "@/components/FigurePage";
import type { Mascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";

type Attempt =
  | { status: "ready" | "running" }
  | { status: "refused"; fields: FieldRefusals; problem?: string }
  /** A captcha comes first. The attempt starts again after it. */
  | { status: "captcha"; account: NewAccount };

interface RegisterProps {
  config: SiteConfig;
  mascot: Mascot;
  /** The code of the invite, or an empty text. */
  invite: string;
  register: RegisterAccount;
  logIn: LogIn["withPassword"];
  solveCaptcha: SolveCaptcha;
  onLoggedIn: () => void;
}

/** The page that creates an account, then opens its session. */
export function Register({
  config,
  mascot,
  invite,
  register,
  logIn,
  solveCaptcha,
  onLoggedIn,
}: RegisterProps): ReactElement {
  const [notice, setNotice] = useState(() => firstNotice(config, invite));
  const [attempt, setAttempt] = useState<Attempt>({ status: "ready" });
  const form = useRef<HTMLFormElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);

  /** The focus goes to the first field to correct. */
  function refuse(fields: FieldRefusals): void {
    flushSync(() => setAttempt({ status: "refused", fields }));
    form.current?.querySelector<HTMLInputElement>("[aria-invalid=true]")?.focus();
  }

  /** The focus goes to the title, because the form that had it is gone. */
  function end(next: Notice): void {
    flushSync(() => setNotice(next));
    heading.current?.focus();
  }

  function explain(error: unknown, account: NewAccount): void {
    if (error instanceof CaptchaRequiredError) {
      setAttempt({ status: "captcha", account });
    } else if (!(error instanceof RegistrationError)) {
      const problem = error instanceof Error ? error.message : "The account was not created.";
      setAttempt({ status: "refused", fields: {}, problem });
    } else if (error.reason === "username_taken") {
      refuse({ username: "Somebody already has this username." });
    } else {
      end(error.reason === "link_invalid" ? "invalid" : "closed");
    }
  }

  async function start(account: NewAccount): Promise<void> {
    if (attempt.status === "running") {
      return;
    }
    const refusals = checkNewAccount(account);
    if (Object.keys(refusals).length > 0) {
      refuse(refusals);
      return;
    }
    const { username, password } = account;
    setAttempt({ status: "running" });
    try {
      await register({ username, password, invite });
    } catch (error) {
      explain(error, account);
      return;
    }
    try {
      await logIn(username, password);
    } catch {
      end("created");
      return;
    }
    onLoggedIn();
  }

  if (notice) {
    return <RegisterNotice notice={notice} mascot={mascot} heading={heading} />;
  }
  return (
    <FigurePage mascot={mascot} title="Create an account">
      <RegisterForm
        form={form}
        running={attempt.status === "running"}
        refusals={attempt.status === "refused" ? attempt.fields : {}}
        problem={attempt.status === "refused" ? attempt.problem : undefined}
        onSubmit={start}
      >
        {config.captcha && attempt.status === "captcha" && (
          <CaptchaStep
            config={config.captcha}
            solve={solveCaptcha}
            onSolved={() => start(attempt.account)}
          >
            <b>Solve the captcha to create your account.</b>
          </CaptchaStep>
        )}
      </RegisterForm>
      <PanelLinks
        links={[
          { to: "/", label: "Home page" },
          { to: "/login", label: "Log in" },
        ]}
      />
    </FigurePage>
  );
}

/** What stops somebody before the form. */
function firstNotice(config: SiteConfig, invite: string): Notice | undefined {
  switch (config.registration_mode) {
    case "disabled":
      return "closed";
    case "invite":
      return invite ? undefined : "uninvited";
    case "open":
      return undefined;
  }
}
