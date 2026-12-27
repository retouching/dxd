import { Link } from "@tanstack/react-router";
import type { ReactElement, Ref } from "react";
import { SIZE } from "@/components/account/size";
import { buttonLook } from "@/components/buttonLook";
import { FigurePage } from "@/components/FigurePage";
import type { Mascot } from "@/mascots";

const NOTICES = {
  closed: {
    title: "Registration is closed",
    text: "Only admins can add accounts to this site.",
  },
  uninvited: {
    title: "You need an invite",
    text: "Admins give invites to this site. If you have one, open its whole link.",
  },
  invalid: {
    title: "This invite does not work",
    text: "Its link is incomplete, too old, canceled or already used. Ask an admin for another one.",
  },
  created: {
    title: "Your account is created",
    text: "The site could not log you in. Use your new password to do it.",
  },
} as const;

export type Notice = keyof typeof NOTICES;

const HOME = { to: "/", label: "Go to the home page" } as const;
const LOGIN = { to: "/login", label: "Log in" } as const;

interface RegisterNoticeProps {
  notice: Notice;
  mascot: Mascot;
  heading: Ref<HTMLHeadingElement>;
}

/** What the registration page says when it has no form to show. */
export function RegisterNotice({ notice, mascot, heading }: RegisterNoticeProps): ReactElement {
  const { title, text } = NOTICES[notice];
  const [main, other] = notice === "created" ? [LOGIN, HOME] : [HOME, LOGIN];
  return (
    <FigurePage mascot={mascot} title={title} heading={heading}>
      <p className="mt-2">{text}</p>
      <div className="mt-4 grid gap-3">
        <Link to={main.to} className={`${buttonLook("main")} ${SIZE}`}>
          <span className="w-even">{main.label}</span>
        </Link>
        <Link to={other.to} className={`${buttonLook("other")} ${SIZE}`}>
          <span className="w-even">{other.label}</span>
        </Link>
      </div>
    </FigurePage>
  );
}
