import type { VNode } from "preact";
import { useState } from "preact/hooks";
import type { Refusals } from "@/account/password";
import {
  checkNewAccount,
  type NewAccount,
  type Register as RegisterAccount,
  RegistrationError,
} from "@/account/registration";
import type { LogIn } from "@/account/types";
import type { SolveCaptcha } from "@/captcha/required";
import { AccountNotice, type NoticeText } from "@/components/account/AccountNotice";
import { PanelLinks } from "@/components/account/PanelLinks";
import { useNotice } from "@/components/account/useNotice";
import { FigurePage } from "@/components/FigurePage";
import { CheckedForm } from "@/components/form/CheckedForm";
import { Field } from "@/components/form/Field";
import { NewPasswordFields } from "@/components/form/NewPasswordFields";
import type { Mascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";

const NOTICES = {
  closed: {
    title: "Registration is closed",
    text: "Only admins can add accounts to this site.",
    next: "home",
  },
  created: {
    title: "Your account is created",
    text: "The site could not log you in. Use your new password to do it.",
    next: "login",
  },
} as const satisfies Record<string, NoticeText>;

interface Values extends NewAccount {
  /** The code of an invite, which only the mode "invite" asks for. */
  invite: string;
}

interface RegisterProps {
  config: SiteConfig;
  mascot: Mascot;
  /** The code of the link that opened the page, or an empty text. */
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
}: RegisterProps): VNode {
  const invited = config.registration_mode === "invite";
  const { notice, heading, show } = useNotice<keyof typeof NOTICES>(() =>
    config.registration_mode === "disabled" ? "closed" : undefined,
  );
  const [account, setAccount] = useState<Values>({ invite, username: "", password: "", again: "" });

  function change(part: Partial<Values>): void {
    setAccount((previous) => ({ ...previous, ...part }));
  }

  function check(values: Values): Refusals<Values> {
    return {
      ...(invited && !values.invite.trim() && { invite: "Enter the code of your invite." }),
      ...checkNewAccount(values),
    };
  }

  async function send({ username, password, ...typed }: Values): Promise<Refusals<Values>> {
    try {
      await register({ username, password, invite: invited ? typed.invite.trim() : "" });
    } catch (error) {
      if (!(error instanceof RegistrationError)) {
        throw error;
      }
      if (error.reason === "username_taken") {
        return { username: "Somebody already has this username." };
      }
      if (error.reason === "link_invalid") {
        return {
          invite:
            "This invite is wrong, too old, canceled or already used. Ask an admin for another one.",
        };
      }
      show("closed");
      return {};
    }
    try {
      await logIn(username, password);
    } catch {
      show("created");
      return {};
    }
    onLoggedIn();
    return {};
  }

  if (notice) {
    return <AccountNotice notice={NOTICES[notice]} mascot={mascot} heading={heading} />;
  }
  return (
    <FigurePage mascot={mascot} title="Create an account">
      <CheckedForm
        values={account}
        check={check}
        send={send}
        captcha={{
          config: config.captcha,
          solve: solveCaptcha,
          text: "Solve the captcha to create your account.",
        }}
        texts={{
          button: "Create the account",
          running: "Creating…",
          failure: "The account was not created.",
        }}
      >
        {(refusals) => (
          <>
            {invited && (
              <Field
                label="Invite code"
                name="invite"
                autoComplete="off"
                value={account.invite}
                onChange={(code) => change({ invite: code })}
                refusal={refusals.invite}
              />
            )}
            <Field
              label="Username"
              name="username"
              autoComplete="username"
              value={account.username}
              onChange={(username) => change({ username })}
              hint="3 to 32 letters, digits, - or _"
              refusal={refusals.username}
            />
            <NewPasswordFields value={account} onChange={change} refusals={refusals} />
          </>
        )}
      </CheckedForm>
      <PanelLinks links={[{ to: "/login", label: "Log in" }]} />
    </FigurePage>
  );
}
