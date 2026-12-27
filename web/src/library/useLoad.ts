import { useCallback, useEffect, useRef, useState } from "react";

export type LoadState<Value> =
  | { status: "loading" }
  /** The last value stays while the next one loads. */
  | { status: "ready"; value: Value; updating: boolean }
  | { status: "failed"; reason: string; error: unknown };

export interface Load<Value> {
  state: LoadState<Value>;
  reload: () => void;
}

/** Asks for a value, and asks again when `load` changes. Only the last answer counts. */
export function useLoad<Value>(load: (signal: AbortSignal) => Promise<Value>): Load<Value> {
  const [state, setState] = useState<LoadState<Value>>({ status: "loading" });
  const running = useRef<AbortController>(undefined);

  const reload = useCallback(() => {
    running.current?.abort();
    const controller = new AbortController();
    running.current = controller;
    const { signal } = controller;
    setState((previous) =>
      previous.status === "ready" ? { ...previous, updating: true } : { status: "loading" },
    );
    load(signal).then(
      (value) => {
        if (!signal.aborted) {
          setState({ status: "ready", value, updating: false });
        }
      },
      (error: unknown) => {
        if (!signal.aborted) {
          const reason = error instanceof Error ? error.message : "The server does not answer.";
          setState({ status: "failed", reason, error });
        }
      },
    );
  }, [load]);

  useEffect(() => {
    reload();
    return () => running.current?.abort();
  }, [reload]);

  return { state, reload };
}
