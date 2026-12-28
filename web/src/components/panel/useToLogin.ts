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
    const { pathname, publicHref: next } = router.latestLocation;
    if (pathname === "/login") {
      return; // already on the way: it must not come back to itself
    }
    router.navigate({ to: "/login", replace: true, state: { next } }).catch(() => undefined);
  }, [router]);
}
