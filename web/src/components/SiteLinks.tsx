import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { PAGE_TITLES } from "@/pages/types";
import { Link } from "@/router/Link";
import type { SiteConfig } from "@/upload/types";

interface SiteLinksProps {
  config: SiteConfig;
  loggedIn: boolean;
  /** Closes the session and shows the page without the account. */
  logOut: () => Promise<void>;
  /** The home page does not have a link to itself. */
  home?: boolean;
}

const LINK =
  "hover:text-accent-dark block px-1.5 py-2 underline-offset-4 hover:underline focus-visible:-outline-offset-2 focus-visible:shadow-none min-[480px]:px-2.5 pointer-coarse:py-3";

const LOG_IN = "site-log-in";

export function SiteLinks({ config, loggedIn, logOut, home = false }: SiteLinksProps): VNode {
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
          {loggedIn ? (
            <Link to="/files" className={LINK}>
              Your files
            </Link>
          ) : (
            <Link to="/login" id={LOG_IN} className={LINK}>
              Log in
            </Link>
          )}
        </li>
        {loggedIn && (
          <li>
            <LogOut logOut={logOut} />
          </li>
        )}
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

function LogOut({ logOut }: Pick<SiteLinksProps, "logOut">): VNode {
  const [running, setRunning] = useState(false);

  async function leave(): Promise<void> {
    if (running) {
      return;
    }
    setRunning(true);
    await logOut();
    document.getElementById(LOG_IN)?.focus(); // the page can have new links, and this button is gone
  }

  return (
    <button type="button" onClick={leave} aria-disabled={running} className={LINK}>
      Log out
    </button>
  );
}
