import { Link } from "@tanstack/react-router";
import { type ComponentProps, type ReactElement, use } from "react";
import { HomeAddress } from "@/components/homeAddress";

/** A link to the home page, from any address. */
export function SiteLink(
  props: Pick<ComponentProps<"a">, "className" | "style" | "translate" | "children">,
): ReactElement {
  const address = use(HomeAddress);
  return address === null ? <Link to="/" {...props} /> : <a href={address} {...props} />;
}
