import { useCallback, useEffect, useState } from "react";
import type { Account } from "@/account/types";
import type { Api } from "@/api/api";
import type { SiteConfig } from "@/upload/types";

/** What a page needs to know before it shows anything. */
export interface Site {
  config: SiteConfig;
  /** Who is logged in, or nobody. */
  account: Account | null;
}

type SiteState =
  { status: "loading" } | { status: "ready"; site: Site } | { status: "failed"; reason: string };

interface SiteLoad {
  state: SiteState;
  /** Asks again after a failure. */
  retry: () => void;
}

/** Asks the server for the settings of the site and for the account of this browser. */
export function useSite(api: Api): SiteLoad {
  const [state, setState] = useState<SiteState>({ status: "loading" });
  const load = useCallback(() => {
    Promise.all([api.config(), api.account()]).then(
      ([config, account]) => setState({ status: "ready", site: { config, account } }),
      (error: unknown) => {
        const reason = error instanceof Error ? error.message : "The server does not answer.";
        setState({ status: "failed", reason });
      },
    );
  }, [api]);
  useEffect(load, [load]);

  return {
    state,
    retry: () => {
      setState({ status: "loading" });
      load();
    },
  };
}
