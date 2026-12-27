import {
  type ReactElement,
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import type { Account } from "@/account/types";
import type { LoadCounts } from "@/api/counts";
import { PanelFrame } from "@/components/panel/PanelFrame";
import { PanelMenu } from "@/components/panel/PanelMenu";
import { PanelContext, type PanelTools } from "@/components/panel/panelContext";
import type { Counts } from "@/library/counts";
import type { Mascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";

const READING_TIME = 5000;

interface PanelProps {
  config: SiteConfig;
  /** Who is logged in, when the panel opens. */
  account: Account;
  mascot: Mascot;
  loadAccount: () => Promise<Account | null>;
  loadCounts: LoadCounts;
  logOut: () => Promise<void>;
  /** The session is over, or nobody is logged in any more. */
  onLeave: () => void;
  /** The page. */
  children: ReactNode;
}

/** The pages for people who are logged in. */
export function Panel({
  config,
  account: first,
  mascot,
  loadAccount,
  loadCounts,
  logOut,
  onLeave,
  children,
}: PanelProps): ReactElement {
  const [account, setAccount] = useState(first);
  const [counts, setCounts] = useState<Counts>({});
  const [message, setMessage] = useState<{ text: string }>();
  const leaving = useRef(false);
  const admin = account.role !== "user";

  const count = useCallback(() => {
    loadCounts(admin).then(setCounts, () => undefined); // the menu works without its numbers
  }, [loadCounts, admin]);
  useEffect(count, [count]);

  useEffect(() => {
    if (!message) {
      return;
    }
    const timer = setTimeout(() => setMessage(undefined), READING_TIME);
    return () => clearTimeout(timer);
  }, [message]);

  const refresh = useCallback(() => {
    count();
    loadAccount().then(
      (next) => (next ? setAccount(next) : onLeave()),
      () => undefined, // the pages say when the server does not answer
    );
  }, [count, loadAccount, onLeave]);

  const tools = useMemo<PanelTools>(
    () => ({ account, config, refresh, say: (text) => setMessage({ text }) }),
    [account, config, refresh],
  );

  async function leave(): Promise<void> {
    if (!leaving.current) {
      leaving.current = true;
      await logOut();
      onLeave();
    }
  }

  return (
    <PanelContext value={tools}>
      <PanelFrame
        mascot={mascot}
        menu={<PanelMenu account={account} counts={counts} onLogOut={leave} />}
      >
        {children}
        <p
          role="status"
          className="border-ink bg-paper fixed bottom-4 left-1/2 z-20 w-max max-w-[calc(100%-2rem)] -translate-x-1/2 border-2 px-4 py-2 font-bold wrap-anywhere shadow-[6px_6px_0_var(--color-accent-dark)] empty:sr-only"
        >
          {message?.text}
        </p>
      </PanelFrame>
    </PanelContext>
  );
}
