import { useCallback, useEffect, useState } from "react";
import type { Api } from "@/api/api";
import type { SiteConfig } from "@/upload/types";

type ConfigState =
  | { status: "loading" }
  | { status: "ready"; config: SiteConfig }
  | { status: "failed"; reason: string };

interface ConfigLoad {
  state: ConfigState;
  /** Asks again after a failure. */
  retry: () => void;
}

/** Asks the server for the settings of the site. */
export function useConfig(api: Api): ConfigLoad {
  const [state, setState] = useState<ConfigState>({ status: "loading" });
  const load = useCallback(() => {
    api.config().then(
      (config) => setState({ status: "ready", config }),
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
