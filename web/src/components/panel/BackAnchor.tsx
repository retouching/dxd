import type { ComponentProps, ReactElement } from "react";
import { Icon } from "@/components/Icon";
import { SQUARE } from "@/components/panel/look";

interface BackAnchorProps extends Omit<ComponentProps<"a">, "children"> {
  /** The name of the page that it opens. */
  page: string;
}

/** The look of a `BackLink`. */
export function BackAnchor({ page, href, ...props }: BackAnchorProps): ReactElement {
  const label = `Back to: ${page}`;
  return (
    <a {...props} href={href} aria-label={label} title={label} className={SQUARE}>
      <Icon name="before" />
    </a>
  );
}
