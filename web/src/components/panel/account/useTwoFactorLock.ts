import { useMatch } from "@tanstack/react-router";
import { useState } from "react";
import type { Account } from "@/account/types";

interface TwoFactorLock {
  /** The server refuses every page to this account. */
  locked: boolean;
  /** The window that sets up two-factor login is open. */
  settingUp: boolean;
}

/** Tells whether an admin has to set up two-factor login first. The lock stays until the window closes, because the window ends with the recovery codes. */
export function useTwoFactorLock({ role, two_factor: on }: Account): TwoFactorLock {
  const match = useMatch({ from: "/_panel/account/$action", shouldThrow: false });
  const settingUp = match?.params.action === "two-factor";
  const needed = role !== "user" && !on;
  const [locked, setLocked] = useState(needed);
  if (needed && !locked) {
    setLocked(true);
  } else if (!(needed || settingUp) && locked) {
    setLocked(false);
  }
  return { locked, settingUp };
}
