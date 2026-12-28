import type { VNode } from "preact";
import { type ToPage, useLink } from "@/router/useLink";

/** A link to a page of the site. */
export function Link(props: ToPage): VNode {
  return <a {...useLink(props)} />;
}
