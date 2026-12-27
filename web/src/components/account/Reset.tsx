import { type ReactElement, useState } from "react";
import {
  checkNewPassword,
  type NewPassword,
  type Refusals,
  ResetLinkError,
  type ResetPassword,
} from "@/account/password";
import type { SolveCaptcha } from "@/captcha/required";
import { AccountNotice, type NoticeText } from "@/components/account/AccountNotice";
import { PanelLinks } from "@/components/account/PanelLinks";
import { useNotice } from "@/components/account/useNotice";
import { FigurePage } from "@/components/FigurePage";
import { CheckedForm } from "@/components/form/CheckedForm";
import { NewPasswordFields } from "@/components/form/NewPasswordFields";
import type { Mascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";

const NOTICES = {
  changed: {
    title: "Your password is changed",
    text: "Your account is logged out on every device. Log in with the new password.",
    next: "login",
  },
  invalid: {
    title: "This reset link does not work",
    text: "It is incomplete, too old, replaced or already used. Ask an admin for another one.",
    next: "home",
  },
} as const satisfies Record<string, NoticeText>;

interface ResetProps {
  config: SiteConfig;
  mascot: Mascot;
  /** The secret code of the link. */
  code: string;
  resetPassword: ResetPassword;
  solveCaptcha: SolveCaptcha;
}

/** The page of a reset link, for somebody who lost their password. */
export function Reset({
  config,
  mascot,
  code,
  resetPassword,
  solveCaptcha,
}: ResetProps): ReactElement {
  const { notice, heading, show } = useNotice<keyof typeof NOTICES>(() =>
    code ? undefined : "invalid",
  );
  const [password, setPassword] = useState<NewPassword>({ password: "", again: "" });

  async function send(chosen: NewPassword): Promise<Refusals<NewPassword>> {
    try {
      await resetPassword(code, chosen.password);
    } catch (error) {
      if (!(error instanceof ResetLinkError)) {
        throw error;
      }
      show("invalid");
      return {};
    }
    show("changed");
    return {};
  }

  if (notice) {
    return <AccountNotice notice={NOTICES[notice]} mascot={mascot} heading={heading} />;
  }
  return (
    <FigurePage mascot={mascot} title="Choose a new password">
      <CheckedForm
        values={password}
        check={checkNewPassword}
        send={send}
        captcha={{
          config: config.captcha,
          solve: solveCaptcha,
          text: "Solve the captcha to change your password.",
        }}
        texts={{
          button: "Change the password",
          running: "Changing…",
          failure: "The password was not changed.",
        }}
      >
        {(refusals) => (
          <NewPasswordFields
            value={password}
            onChange={(part) => setPassword((previous) => ({ ...previous, ...part }))}
            refusals={refusals}
          />
        )}
      </CheckedForm>
      <PanelLinks
        links={[
          { to: "/", label: "Home page" },
          { to: "/login", label: "Log in" },
        ]}
      />
    </FigurePage>
  );
}
