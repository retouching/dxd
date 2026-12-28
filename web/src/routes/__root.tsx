import { createRootRouteWithContext, Link, Outlet, useLocation } from "@tanstack/react-router";
import { lazy, type ReactElement, Suspense } from "react";
import { HomeLink, type HomeLinkProps } from "@/components/homeLink";
import type { SiteContext } from "@/context";

export const Route = createRootRouteWithContext<SiteContext>()({
  component: Site,
  notFoundComponent: NotFoundRoute,
});

function Site(): ReactElement {
  return (
    <HomeLink value={RouterLink}>
      <Outlet />
    </HomeLink>
  );
}

function RouterLink(props: HomeLinkProps): ReactElement {
  return <Link to="/" {...props} />;
}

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
