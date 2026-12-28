import { useCallback } from "preact/hooks";
import { useRouter } from "@/router/routerContext";

/** Leads to the login page, which comes back to the current page. */
export function useToLogin(): () => void {
  const router = useRouter();
  return useCallback(() => {
    const { path, href: next } = router.now();
    if (path === "/login") {
      return; // already on the way: it must not come back to itself
    }
    router.go("/login", { replace: true, state: { next } }).catch(() => undefined);
  }, [router]);
}
