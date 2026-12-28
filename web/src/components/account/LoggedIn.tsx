import type { VNode } from "preact";
import { useState } from "preact/hooks";
import type { Account } from "@/account/types";
import { buttonLook } from "@/components/buttonLook";
import { FigurePage } from "@/components/FigurePage";
import { SIZE } from "@/components/form/size";
import type { Mascot } from "@/mascots";
import { Link } from "@/router/Link";

interface LoggedInProps {
  account: Account;
  mascot: Mascot;
  logOut: () => Promise<void>;
  onLoggedOut: () => void;
}

/** What the login page shows to somebody who is already logged in. */
export function LoggedIn({ account, mascot, logOut, onLoggedOut }: LoggedInProps): VNode {
  const [running, setRunning] = useState(false);

  async function leave(): Promise<void> {
    if (running) {
      return;
    }
    setRunning(true);
    await logOut();
    onLoggedOut();
  }

  return (
    <FigurePage mascot={mascot} title="You are logged in">
      <p className="mt-2 wrap-anywhere">
        This browser uses the account <b>{account.username}</b>.
      </p>
      <div className="mt-4 grid gap-3">
        <Link to="/files" className={`${buttonLook("main")} ${SIZE}`}>
          <span className="w-even">Go to your files</span>
        </Link>
        <button
          type="button"
          onClick={leave}
          aria-disabled={running}
          className={`${buttonLook("other")} ${SIZE}`}
        >
          <span className="w-even">{running ? "Logging out…" : "Log out"}</span>
        </button>
      </div>
    </FigurePage>
  );
}
