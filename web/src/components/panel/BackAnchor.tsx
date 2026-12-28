import type { VNode } from "preact";
import { Icon } from "@/components/Icon";
import { SQUARE } from "@/components/panel/look";
import type { LinkProps } from "@/router/useLink";

interface BackAnchorProps extends Omit<LinkProps, "children"> {
  /** The name of the page that it opens. */
  page: string;
}

/** The look of a `BackLink`. */
export function BackAnchor({ page, href, ...props }: BackAnchorProps): VNode {
  const label = `Back to: ${page}`;
  return (
    <a {...props} href={href} aria-label={label} title={label} className={SQUARE}>
      <Icon name="before" />
    </a>
  );
}
