import type { ReactElement } from "react";
import { type ToPage, useLink } from "@/router/useLink";

/** A link to a page of the site. */
export function Link(props: ToPage): ReactElement {
  return <a {...useLink(props)} />;
}
