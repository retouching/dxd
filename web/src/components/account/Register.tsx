import { type ReactElement, useState } from "react";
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
  uninvited: {
    title: "You need an invite",
    text: "Admins give invites to this site. If you have one, open its whole link.",
    next: "home",
  },
  invalid: {
    title: "This invite does not work",
    text: "Its link is incomplete, too old, canceled or already used. Ask an admin for another one.",
    next: "home",
  },
  created: {
    title: "Your account is created",
    text: "The site could not log you in. Use your new password to do it.",
    next: "login",
  },
} as const satisfies Record<string, NoticeText>;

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
  const { notice, heading, show } = useNotice(() => firstNotice(config, invite));
  const [account, setAccount] = useState<NewAccount>({ username: "", password: "", again: "" });

  function change(part: Partial<NewAccount>): void {
    setAccount((previous) => ({ ...previous, ...part }));
  }

  async function send({ username, password }: NewAccount): Promise<Refusals<NewAccount>> {
    try {
      await register({ username, password, invite });
    } catch (error) {
      if (!(error instanceof RegistrationError)) {
        throw error;
      }
      if (error.reason === "username_taken") {
        return { username: "Somebody already has this username." };
      }
      show(error.reason === "link_invalid" ? "invalid" : "closed");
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
        check={checkNewAccount}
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
function firstNotice(config: SiteConfig, invite: string): keyof typeof NOTICES | undefined {
  switch (config.registration_mode) {
    case "disabled":
      return "closed";
    case "invite":
      return invite ? undefined : "uninvited";
    case "open":
      return undefined;
  }
}
