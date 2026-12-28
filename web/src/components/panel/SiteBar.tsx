import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { panelButton } from "@/components/panel/look";

interface SiteBarProps {
  /** Another button, at the right of the one that opens the home page. */
  children?: ReactNode;
}

/** The top of the menu of the panel: the name of the site and the way back to its home page. */
export function SiteBar({ children }: SiteBarProps): ReactElement {
  return (
    <div className="flex items-center gap-2 py-2 pr-2.5 pl-3 min-[960px]:px-4 min-[960px]:pt-3 min-[960px]:pb-2.5">
      <Link to="/" translate="no" className="site-name mr-auto">
        dxd.moe
      </Link>
      <Link to="/" className={panelButton("other")}>
        Home
      </Link>
      {children}
    </div>
  );
}
