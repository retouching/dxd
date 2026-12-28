import { useState } from "preact/hooks";

export interface Selection {
  chosen: ReadonlySet<string>;
  /** Whether a phone shows the boxes. Larger screens always do. */
  picking: boolean;
  toggle: (id: string) => void;
  /** Chooses these items only. */
  set: (ids: readonly string[]) => void;
  startPicking: () => void;
  /** Chooses nothing, and hides the boxes. */
  stop: () => void;
}

/** The items that people choose in a list. Another scope, such as another page, starts without any. */
export function useSelection(scope: string): Selection {
  const [state, setState] = useState({ scope, picking: false, chosen: new Set<string>() });
  const current =
    state.scope === scope ? state : { scope, picking: false, chosen: new Set<string>() };
  const choose = (chosen: Set<string>): void => setState({ ...current, chosen });
  return {
    chosen: current.chosen,
    picking: current.picking || current.chosen.size > 0,
    toggle: (id) => {
      const chosen = new Set(current.chosen);
      if (!chosen.delete(id)) {
        chosen.add(id);
      }
      choose(chosen);
    },
    set: (ids) => choose(new Set(ids)),
    startPicking: () => setState({ ...current, picking: true }),
    stop: () => setState({ scope, picking: false, chosen: new Set() }),
  };
}
