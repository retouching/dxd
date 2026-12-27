import { createContext, useContext } from "react";
import type { Account } from "@/account/types";
import type { SiteConfig } from "@/upload/types";

/** What every page of the panel can use. */
export interface PanelTools {
  account: Account;
  config: SiteConfig;
  /** Asks again for the account and for the numbers of the menu, after a change. */
  refresh: () => void;
  /** Says for a moment what an action did. */
  say: (message: string) => void;
}

export const PanelContext = createContext<PanelTools | undefined>(undefined);

export function usePanel(): PanelTools {
  const tools = useContext(PanelContext);
  if (!tools) {
    throw new Error("this component is only for the panel");
  }
  return tools;
}
