import type { LoadList } from "@/library/types";

/** A link that creates one account. */
export interface Invite {
  id: string;
  created_at: number;
  expires_at: number;
}

export interface NewInvite extends Invite {
  /** The server only says it once. */
  url: string;
}

/** Addresses that cannot upload without an account. */
export interface AddressBlock {
  id: string;
  /** An address, or a range such as "192.0.2.0/24". */
  range: string;
  /** `null` never ends. */
  until: number | null;
  created_at: number;
}

/** Who can come to the site. Every function rejects with an error whose message can be shown. */
export interface SiteAccess {
  invites: LoadList<Invite>;
  createInvites: (count: number) => Promise<readonly NewInvite[]>;
  cancelInvite: (id: string) => Promise<void>;
  blocks: LoadList<AddressBlock>;
  /** Blocks an address for a number of seconds, or for good with `null`. */
  block: (range: string, duration: number | null) => Promise<void>;
  unblock: (id: string) => Promise<void>;
}

export const MOST_INVITES = 100;

export const RANGE_MISTAKE = "Enter an IP address, or a range such as 192.0.2.0/24.";
