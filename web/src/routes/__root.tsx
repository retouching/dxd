import { createRootRoute, Outlet, useLocation } from "@tanstack/react-router";
import { lazy, type ReactElement, Suspense } from "react";

export const Route = createRootRoute({ component: Outlet, notFoundComponent: NotFoundRoute });

const NotFound = lazy(async () => {
  const { NotFound: component } = await import("@/components/NotFound");
  return { default: component };
});

function NotFoundRoute(): ReactElement {
  const search = new URLSearchParams(useLocation({ select: ({ searchStr }) => searchStr }));
  return (
    <Suspense>
      <NotFound
        scene={search.get("scene") ?? undefined}
        mascot={search.get("mascot") ?? undefined}
      />
    </Suspense>
  );
}
