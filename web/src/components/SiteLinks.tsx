import { Link, useLocation } from "@tanstack/react-router";
import type { ReactElement } from "react";
import { PAGE_TITLES } from "@/pages/types";
import type { SiteConfig } from "@/upload/types";

interface SiteLinksProps {
  config: SiteConfig;
  loggedIn: boolean;
}

const LINK =
  "hover:text-accent-dark block px-1.5 py-2 underline-offset-4 hover:underline focus-visible:-outline-offset-2 focus-visible:shadow-none min-[480px]:px-2.5 pointer-coarse:py-3";

export function SiteLinks({ config, loggedIn }: SiteLinksProps): ReactElement {
  const home = useLocation({ select: ({ pathname }) => pathname === "/" });
  return (
    <nav aria-label="Site" className="border-ink bg-paper w-even border-2">
      <ul className="flex flex-wrap justify-center px-2">
        {!home && (
          <li>
            <Link to="/" className={LINK}>
              Upload files
            </Link>
          </li>
        )}
        <li>
          <Link to={loggedIn ? "/files" : "/login"} className={LINK}>
            {loggedIn ? "Your files" : "Log in"}
          </Link>
        </li>
        {config.registration_mode === "open" && !loggedIn && (
          <li>
            <Link to="/register" className={LINK}>
              Register
            </Link>
          </li>
        )}
        {config.pages.map((name) => (
          <li key={name}>
            <Link to={`/${name}`} className={LINK}>
              {PAGE_TITLES[name]}
            </Link>
          </li>
        ))}
        <li>
          <a href="https://github.com/retouching/dxd.moe" className={LINK}>
            Source code
          </a>
        </li>
      </ul>
    </nav>
  );
}
