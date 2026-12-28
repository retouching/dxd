import type { VNode } from "preact";
import type { LinkProps } from "@/router/useLink";

interface MenuAnchorProps extends LinkProps {
  /** Something is lost after it. */
  danger?: boolean;
}

/** The look of a `MenuLink`. */
export function MenuAnchor({ danger = false, children, ...props }: MenuAnchorProps): VNode {
  return (
    <a
      {...props}
      role="menuitem"
      tabIndex={-1}
      className={`hover:bg-tile focus-visible:bg-tile px-3 py-1.5 text-left whitespace-nowrap focus-visible:shadow-none focus-visible:-outline-offset-2 pointer-coarse:py-2.5 ${danger ? "text-alert font-bold" : ""}`}
    >
      {children}
    </a>
  );
}
