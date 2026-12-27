import type { ReactElement } from "react";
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

export function SiteLinks({ config, loggedIn }: SiteLinksProps): ReactElement {
  const pathOf = useSitePath();
  const links = [
    { href: pathOf("/login"), label: loggedIn ? "Log out" : "Log in" },
    ...(config.registration_mode === "open" && !loggedIn
      ? [{ href: pathOf("/register"), label: "Register" }]
      : []),
    ...config.pages.map((page) => ({ href: pathOf(`/${page}`), label: PAGES[page] })),
    { href: "https://github.com/retouching/dxd.moe", label: "Source code" },
  ];
  return (
    <nav aria-label="Site" className="border-ink bg-paper w-even border-2">
      <ul className="flex flex-wrap justify-center px-2">
        {links.map(({ href, label }) => (
          <li key={href}>
            <a
              href={href}
              className="hover:text-accent-dark block px-1.5 py-2 underline-offset-4 hover:underline focus-visible:shadow-none focus-visible:-outline-offset-2 min-[480px]:px-2.5 pointer-coarse:py-3"
            >
              {label}
            </a>
          </li>
        ))}
      </ul>
    </nav>
  );
}
