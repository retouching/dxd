import { useRouter } from "@tanstack/react-router";
import { useCallback } from "react";

declare module "@tanstack/react-router" {
  interface HistoryState {
    /** The page of the panel that opens after a login. */
    next?: string;
  }
}

/** Leads to the login page, which comes back to the current page. */
export function useToLogin(): () => void {
  const router = useRouter();
  return useCallback(() => {
    const next = router.latestLocation.publicHref;
    router.navigate({ to: "/login", replace: true, state: { next } }).catch(() => undefined);
  }, [router]);
}
