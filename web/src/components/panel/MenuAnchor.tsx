import type { ComponentProps, ReactElement } from "react";

interface MenuAnchorProps extends ComponentProps<"a"> {
  /** Something is lost after it. */
  danger?: boolean;
}

/** The look of a `MenuLink`. */
export function MenuAnchor({ danger = false, children, ...props }: MenuAnchorProps): ReactElement {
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
