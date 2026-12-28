import type { VNode } from "preact";
import { useContext } from "preact/hooks";
import { HomeLink, type HomeLinkProps } from "@/components/homeLink";

/** A link to the home page, from any address. */
export function SiteLink(props: HomeLinkProps): VNode {
  const Home = useContext(HomeLink);
  if (!Home) {
    throw new Error("nothing gives the link to the home page");
  }
  return <Home {...props} />;
}
