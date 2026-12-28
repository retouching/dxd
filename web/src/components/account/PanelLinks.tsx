import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";

interface PanelLinksProps {
  links: readonly { to: "/login" | "/register"; label: string }[];
}

/** The links under a form. */
export function PanelLinks({ links }: PanelLinksProps): ReactElement | null {
  if (links.length === 0) {
    return null;
  }
  return (
    <p className="mt-4 flex flex-wrap gap-x-5 gap-y-1 pointer-coarse:mt-2 pointer-coarse:-mb-2">
      {links.map(({ to, label }) => (
        <Link
          key={to}
          to={to}
          className="text-link hover:text-accent-dark underline pointer-coarse:grid pointer-coarse:min-h-11 pointer-coarse:items-center"
        >
          {label}
        </Link>
      ))}
    </p>
  );
}
