import type { RefObject } from "preact";
import type { SiteAccount } from "@/admin/accounts";

/** The parts of the page of an account. */
export type AccountTab = "account" | "files" | "albums";

/** An account whose page is open, for what is below its tabs. */
export interface OpenedAccount {
  account: SiteAccount;
  /** The title of the page. */
  heading: RefObject<HTMLHeadingElement | null>;
  /** Asks for the account and its numbers again. */
  onChange: () => void;
}
