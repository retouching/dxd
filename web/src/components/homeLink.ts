import { type ComponentProps, createContext, type ReactElement } from "react";

export type HomeLinkProps = Pick<
  ComponentProps<"a">,
  "className" | "style" | "translate" | "children"
>;

/** The link to the home page. The root of the site gives the one of the router, and the address of the private files gives a plain one, so its page never loads the router. */
export const HomeLink = createContext<((props: HomeLinkProps) => ReactElement) | null>(null);
