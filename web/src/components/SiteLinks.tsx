import type { VNode } from "preact";
import { PAGE_TITLES } from "@/pages/types";
import { Link } from "@/router/Link";
import type { SiteConfig } from "@/upload/types";

interface SiteLinksProps {
  config: SiteConfig;
  loggedIn: boolean;
  /** The home page does not have a link to itself. */
  home?: boolean;
}

const LINK =
  "hover:text-accent-dark block px-1.5 py-2 underline-offset-4 hover:underline focus-visible:-outline-offset-2 focus-visible:shadow-none min-[480px]:px-2.5 pointer-coarse:py-3";

export function SiteLinks({ config, loggedIn, home = false }: SiteLinksProps): VNode {
  return (
    <nav aria-label="Site" className="border-ink bg-paper w-even border-2">
      <ul className="flex flex-wrap justify-center px-2">
        {!home && (
          <li>
            <Link to="/" className={LINK}>
              Home
            </Link>
          </li>
        )}
        <li>
          <Link to={loggedIn ? "/files" : "/login"} className={LINK}>
            {loggedIn ? "Your files" : "Log in"}
          </Link>
        </li>
        {config.registration_mode !== "disabled" && !loggedIn && (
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
          <Link to="/upload-api" className={LINK}>
            API
          </Link>
        </li>
        <li>
          <a href="https://github.com/retouching/dxd" className={LINK}>
            Source code
          </a>
        </li>
      </ul>
    </nav>
  );
}
