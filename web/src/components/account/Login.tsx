import { Link } from "@tanstack/react-router";
import { type ReactElement, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { hasPasskeys } from "@/account/passkey";
import { type LogIn, LogInExpiredError } from "@/account/types";
import { CaptchaRequiredError, type SolveCaptcha } from "@/captcha/required";
import { CodeForm } from "@/components/account/CodeForm";
import { PasswordForm } from "@/components/account/PasswordForm";
import { CaptchaStep } from "@/components/CaptchaStep";
import { FigurePage } from "@/components/FigurePage";
import { useSitePath } from "@/components/useSitePath";
import type { Mascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";

type Step = { name: "password" } | { name: "code"; challenge: string };

type Way = "password" | "passkey";

type Attempt =
  | { status: "ready" | "running" }
  | { status: "refused"; reason: string }
  /** A captcha comes first. The attempt starts again after it. */
  | { status: "captcha"; way: Way };

interface LoginProps {
  config: SiteConfig;
  mascot: Mascot;
  logIn: LogIn;
  solveCaptcha: SolveCaptcha;
  onLoggedIn: () => void;
}

export function Login({
  config,
  mascot,
  logIn,
  solveCaptcha,
  onLoggedIn,
}: LoginProps): ReactElement {
  const pathOf = useSitePath();
  const [step, setStep] = useState<Step>({ name: "password" });
  const [attempt, setAttempt] = useState<Attempt>({ status: "ready" });
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const secret = useRef<HTMLInputElement>(null);

  /** Shows a step and selects its secret, so typing replaces the one that was refused. */
  function ask(next: Step, reason?: string): void {
    flushSync(() => {
      setStep(next);
      if (next.name !== step.name) {
        setPassword("");
      }
      setAttempt(reason === undefined ? { status: "ready" } : { status: "refused", reason });
    });
    secret.current?.focus();
    secret.current?.select();
  }

  async function start(way: Way): Promise<void> {
    if (attempt.status === "running") {
      return;
    }
    setAttempt({ status: "running" });
    try {
      if (way === "passkey") {
        await logIn.withPasskey();
        onLoggedIn();
        return;
      }
      const next = await logIn.withPassword(username, password);
      if (next.name === "code") {
        ask(next);
      } else {
        onLoggedIn();
      }
    } catch (error) {
      if (error instanceof CaptchaRequiredError) {
        setAttempt({ status: "captcha", way });
      } else if (way === "passkey") {
        setAttempt({ status: "refused", reason: reasonOf(error) });
      } else {
        ask(step, reasonOf(error));
      }
    }
  }

  async function confirm(challenge: string, code: string): Promise<void> {
    if (attempt.status === "running") {
      return;
    }
    setAttempt({ status: "running" });
    try {
      await logIn.withCode(challenge, code);
      onLoggedIn();
    } catch (error) {
      ask(error instanceof LogInExpiredError ? { name: "password" } : step, reasonOf(error));
    }
  }

  const running = attempt.status === "running";
  const refusal = attempt.status === "refused" ? attempt.reason : undefined;

  return (
    <FigurePage mascot={mascot} title="Log in">
      {step.name === "code" ? (
        <CodeForm
          running={running}
          refusal={refusal}
          field={secret}
          onSubmit={(code) => confirm(step.challenge, code)}
        />
      ) : (
        <PasswordForm
          username={username}
          password={password}
          onUsername={setUsername}
          onPassword={setPassword}
          running={running}
          refusal={refusal}
          field={secret}
          onSubmit={() => start("password")}
          onPasskey={hasPasskeys() ? () => start("passkey") : undefined}
        >
          {config.captcha && attempt.status === "captcha" && (
            <CaptchaStep
              config={config.captcha}
              solve={solveCaptcha}
              onSolved={() => start(attempt.way)}
            >
              <b>Solve the captcha to log in.</b>
            </CaptchaStep>
          )}
        </PasswordForm>
      )}
      <p className="mt-4 flex flex-wrap gap-x-5 gap-y-1 pointer-coarse:mt-2 pointer-coarse:-mb-2">
        <Link to="/" className={LINK}>
          Home page
        </Link>
        {config.registration_mode === "open" && (
          <a href={pathOf("/register")} className={LINK}>
            Create an account
          </a>
        )}
      </p>
    </FigurePage>
  );
}

const LINK =
  "text-link hover:text-accent-dark underline pointer-coarse:grid pointer-coarse:min-h-11 pointer-coarse:items-center";

function reasonOf(error: unknown): string {
  return error instanceof Error ? error.message : "The login did not work. Try again.";
}
