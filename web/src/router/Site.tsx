import type { VNode } from "preact";
import { useLayoutEffect, useState } from "preact/hooks";
import { HomeLink, type HomeLinkProps } from "@/components/homeLink";
import { Link } from "@/router/Link";
import type { Router } from "@/router/router";
import { PlaceContext, RouterContext } from "@/router/routerContext";

/** Shows the page of the router, and the panel around it when it is one of its pages. */
export function Site({ router }: { router: Router }): VNode | null {
  const [shown, setShown] = useState(router.shown);
  useLayoutEffect(() => router.onShow(setShown), [router]);
  useLayoutEffect(() => {
    if (shown?.top) {
      window.scrollTo(0, 0);
    }
  }, [shown]);
  if (!shown) {
    return null;
  }
  const { api } = router;
  const { place, id, rest, page, panel, site, text, waits } = shown;
  const Page = (waits && page.Waits) || page.Page;
  const content = <Page api={api} place={place} id={id} rest={rest} text={text} />;
  return (
    <RouterContext value={router}>
      <PlaceContext value={place}>
        <HomeLink value={ToHome}>
          {panel && waits && <panel.Waits place={place} />}
          {panel && !waits && (
            <panel.Panel api={api} place={place} site={site}>
              {content}
            </panel.Panel>
          )}
          {!panel && content}
        </HomeLink>
      </PlaceContext>
    </RouterContext>
  );
}

function ToHome(props: HomeLinkProps): VNode {
  return <Link to="/" {...props} />;
}
