import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import type { Api, Site } from "@/api/api";
import { flushSync } from "@/library/flushSync";

type SiteState =
  { status: "loading" } | { status: "ready"; site: Site } | { status: "failed"; reason: string };

interface SiteLoad {
  state: SiteState;
  /** Asks again after a failure. */
  retry: () => void;
  /** Closes the session. The page then shows what people without an account see. */
  logOut: () => Promise<void>;
}

/** Asks the server for the settings of the site and for the account of this browser. What the last page learned comes at once, and stays when the server does not answer. A page that needs a `fresh` answer waits for it, unless its route already has this `answer`. */
export function useSite(api: Api, fresh: boolean, answer?: Site): SiteLoad {
  const [state, setState] = useState<SiteState>(() => {
    const site = answer ?? (fresh ? undefined : api.known());
    return site ? { status: "ready", site } : { status: "loading" };
  });
  const last = useRef(0); // only the last question counts: the others can be about a session that is over
  const load = useCallback(() => {
    last.current += 1;
    const question = last.current;
    function answered(next: (shown: SiteState) => SiteState): void {
      if (question === last.current) {
        setState(next);
      }
    }
    Promise.all([api.config(), api.account()]).then(
      ([config, account]) => answered(() => ({ status: "ready", site: { config, account } })),
      (error: unknown) => {
        const reason = error instanceof Error ? error.message : "The server does not answer.";
        answered((shown) => (shown.status === "ready" ? shown : { status: "failed", reason }));
      },
    );
  }, [api]);
  useEffect(() => {
    if (!answer) {
      load();
    }
  }, [load, answer]);

  return {
    state,
    retry: () => {
      setState({ status: "loading" });
      load();
    },
    logOut: async () => {
      await api.logOut();
      flushSync(() =>
        setState((shown) =>
          shown.status === "ready"
            ? { status: "ready", site: { ...shown.site, account: null } }
            : shown,
        ),
      );
      load(); // so the next page knows that nobody is logged in
    },
  };
}
