import { useState } from "preact/hooks";

interface Action {
  running: boolean;
  /** Why the last attempt failed. */
  problem: string | undefined;
  /** Does nothing while another attempt runs. */
  run: (action: () => Promise<void>) => Promise<void>;
}

/** The state of a button that asks something to the server. */
export function useAction(): Action {
  const [state, setState] = useState<{ running: boolean; problem?: string }>({ running: false });
  return {
    running: state.running,
    problem: state.problem,
    run: async (action) => {
      if (state.running) {
        return;
      }
      setState({ running: true });
      try {
        await action();
        setState({ running: false });
      } catch (error) {
        const problem = error instanceof Error ? error.message : "It did not work. Try again.";
        setState({ running: false, problem });
      }
    },
  };
}
