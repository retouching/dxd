import { Link } from "@tanstack/react-router";
import type { ReactElement, Ref } from "react";
import { buttonLook } from "@/components/buttonLook";
import { FigurePage } from "@/components/FigurePage";
import { SIZE } from "@/components/form/size";
import type { Mascot } from "@/mascots";

const HOME = { to: "/", label: "Go to the home page" } as const;
const LOGIN = { to: "/login", label: "Log in" } as const;

export interface NoticeText {
  title: string;
  text: string;
  /** Where people most likely want to go. */
  next: "home" | "login";
}

interface AccountNoticeProps {
  notice: NoticeText;
  mascot: Mascot;
  /** To give the focus to the title. */
  heading?: Ref<HTMLHeadingElement>;
}

/** What a page says when it has nothing else to show. */
export function AccountNotice({ notice, mascot, heading }: AccountNoticeProps): ReactElement {
  const [main, other] = notice.next === "login" ? [LOGIN, HOME] : [HOME, LOGIN];
  return (
    <FigurePage mascot={mascot} title={notice.title} {...(heading && { heading })}>
      <p className="mt-2">{notice.text}</p>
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
