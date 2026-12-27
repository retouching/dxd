import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { useSitePath } from "@/components/useSitePath";
import type { PageName, SiteConfig } from "@/upload/types";

const PAGES: Readonly<Record<PageName, string>> = {
  faq: "FAQ",
  privacy: "Privacy",
  terms: "Terms",
};

interface SiteLinksProps {
  config: SiteConfig;
  loggedIn: boolean;
}

const LINK =
  "hover:text-accent-dark block px-1.5 py-2 underline-offset-4 hover:underline focus-visible:-outline-offset-2 focus-visible:shadow-none min-[480px]:px-2.5 pointer-coarse:py-3";

export function SiteLinks({ config, loggedIn }: SiteLinksProps): ReactElement {
  const pathOf = useSitePath();
  const anchor = (href: string, label: string): ReactNode => (
    <li key={href}>
      <a href={href} className={LINK}>
        {label}
      </a>
    </li>
  );
  return (
    <nav aria-label="Site" className="border-ink bg-paper w-even border-2">
      <ul className="flex flex-wrap justify-center px-2">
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
        {config.pages.map((page) => anchor(pathOf(`/${page}`), PAGES[page]))}
        {anchor("https://github.com/retouching/dxd.moe", "Source code")}
      </ul>
    </nav>
  );
}
