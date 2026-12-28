import { useCallback, useEffect, useState } from "react";
import type { Api, Site } from "@/api/api";

type SiteState =
  { status: "loading" } | { status: "ready"; site: Site } | { status: "failed"; reason: string };

interface SiteLoad {
  state: SiteState;
  /** Asks again after a failure. */
  retry: () => void;
}

/** Asks the server for the settings of the site and for the account of this browser. What the last page learned comes at once, and stays when the server does not answer. A page that needs a `fresh` answer waits for it. */
export function useSite(api: Api, fresh: boolean): SiteLoad {
  const [state, setState] = useState<SiteState>(() => {
    const site = fresh ? undefined : api.known();
    return site ? { status: "ready", site } : { status: "loading" };
  });
  const load = useCallback(() => {
    Promise.all([api.config(), api.account()]).then(
      ([config, account]) => setState({ status: "ready", site: { config, account } }),
      (error: unknown) => {
        const reason = error instanceof Error ? error.message : "The server does not answer.";
        setState((shown) => (shown.status === "ready" ? shown : { status: "failed", reason }));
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
