import type { ReactElement } from "react";
import { BackAnchor } from "@/components/panel/BackAnchor";
import type { Address } from "@/router/addresses";
import { useLink } from "@/router/useLink";

interface BackLinkProps {
  to: Address;
  /** The name of the page that it opens. */
  page: string;
}

/** Goes up to the page that holds this one. It is at the left of the title. */
export function BackLink({ to, page }: BackLinkProps): ReactElement {
  return <BackAnchor {...useLink({ to })} page={page} />;
}
