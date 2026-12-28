import type { ComponentProps, ReactElement } from "react";
import { MenuAnchor } from "@/components/panel/MenuAnchor";
import { type ToPage, useLink } from "@/router/useLink";

/** An action of a `RowMenu`. It opens a window that has its own address. */
export function MenuLink({
  danger = false,
  ...props
}: ToPage<ComponentProps<typeof MenuAnchor>>): ReactElement {
  return <MenuAnchor {...useLink(props)} danger={danger} />;
}
