import type { ComponentChildren, VNode } from "preact";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "preact/hooks";
import type { AccountSettings } from "@/account/settings";
import type { Account } from "@/account/types";
import type { LoadCounts } from "@/api/counts";
import { TwoFactorNeeded } from "@/components/panel/account/TwoFactorNeeded";
import { useTwoFactorLock } from "@/components/panel/account/useTwoFactorLock";
import { PanelFrame } from "@/components/panel/PanelFrame";
import { PanelMenu } from "@/components/panel/PanelMenu";
import { PanelContext, type PanelTools } from "@/components/panel/panelContext";
import { useSudo } from "@/components/panel/useSudo";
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
  loadConfig: () => Promise<SiteConfig>;
  loadCounts: LoadCounts;
  settings: AccountSettings;
  logOut: () => Promise<void>;
  onLoggedOut: () => void;
  /** The session ended without a choice of the person. */
  onSessionOver: () => void;
  /** The page. */
  children: ComponentChildren;
}

/** The pages for people who are logged in. */
export function Panel({
  config: firstConfig,
  account: first,
  mascot,
  loadAccount,
  loadConfig,
  loadCounts,
  settings,
  logOut,
  onLoggedOut,
  onSessionOver,
  children,
}: PanelProps): VNode {
  const [account, setAccount] = useState(first);
  const [config, setConfig] = useState(firstConfig);
  const [counts, setCounts] = useState<Counts>({});
  const [message, setMessage] = useState<{ text: string }>();
  const here = useRef(false); // until the person logs out or opens a page outside of the panel
  const admin = account.role !== "user";
  const { locked, settingUp } = useTwoFactorLock(account);

  useLayoutEffect(() => {
    here.current = true;
    return () => {
      here.current = false;
    };
  }, []);

  const count = useCallback(() => {
    if (!locked) {
      loadCounts(admin).then(setCounts, () => undefined); // the menu works without its numbers
    }
  }, [loadCounts, admin, locked]);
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
    loadConfig().then(setConfig, () => undefined); // the last one still works
    loadAccount().then(
      (next) => {
        if (next) {
          setAccount(next);
        } else if (here.current) {
          onSessionOver();
        }
      },
      () => undefined, // the pages say when the server does not answer
    );
  }, [count, loadConfig, loadAccount, onSessionOver]);

  const { confirmed, dialog } = useSudo(account, settings.confirm);
  const tools = useMemo<PanelTools>(
    () => ({ account, config, refresh, confirmed, say: (text) => setMessage({ text }) }),
    [account, config, refresh, confirmed],
  );

  async function leave(): Promise<void> {
    if (here.current) {
      here.current = false;
      await logOut();
      onLoggedOut();
    }
  }

  return (
    <PanelContext value={tools}>
      <PanelFrame
        mascot={mascot}
        menu={<PanelMenu account={account} counts={counts} locked={locked} onLogOut={leave} />}
      >
        {locked ? <TwoFactorNeeded settings={settings} opened={settingUp} /> : children}
        <p
          role="status"
          className="border-ink bg-paper fixed bottom-4 left-1/2 z-20 w-max max-w-[calc(100%-2rem)] -translate-x-1/2 border-2 px-4 py-2 font-bold wrap-anywhere shadow-[6px_6px_0_var(--color-accent-dark)] empty:sr-only"
        >
          {message?.text}
        </p>
        {dialog}
      </PanelFrame>
    </PanelContext>
  );
}
