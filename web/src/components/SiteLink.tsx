import { type ReactElement, use } from "react";
import { HomeLink, type HomeLinkProps } from "@/components/homeLink";

/** A link to the home page, from any address. */
export function SiteLink(props: HomeLinkProps): ReactElement {
  const Home = use(HomeLink);
  if (!Home) {
    throw new Error("nothing gives the link to the home page");
  }
  return <Home {...props} />;
}
