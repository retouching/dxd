import type { VNode } from "preact";
import { MenuAnchor } from "@/components/panel/MenuAnchor";
import { type ToPage, useLink } from "@/router/useLink";

interface MenuLinkProps extends ToPage {
  /** Something is lost after it. */
  danger?: boolean;
}

/** An action of a `RowMenu`. It opens a window that has its own address. */
export function MenuLink({ danger = false, ...props }: MenuLinkProps): VNode {
  return <MenuAnchor {...useLink(props)} danger={danger} />;
}
