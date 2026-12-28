import { useEffect, useState } from "preact/hooks";

/** Leads to the page of an address whose window has nothing to show. `Navigate` would start again each time the page is drawn. */
export function ToPage({ open }: { open: () => Promise<void> }): null {
  const [first] = useState(() => open);
  useEffect(() => {
    first().catch(() => undefined);
  }, [first]);
  return null;
}
