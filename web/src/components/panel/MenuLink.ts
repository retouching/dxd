import { createLink } from "@tanstack/react-router";
import { MenuAnchor } from "@/components/panel/MenuAnchor";

/** An action of a `RowMenu`. It opens a window that has its own address. */
export const MenuLink = createLink(MenuAnchor);
