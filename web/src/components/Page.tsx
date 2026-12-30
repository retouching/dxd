import type { ComponentChildren, VNode } from "preact";
import type { Account } from "@/account/types";
import { Medallion } from "@/components/Medallion";
import { SiteLinks } from "@/components/SiteLinks";
import type { Mascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";

interface PageProps {
  /** The settings of the site, once the server has sent them. */
  config?: SiteConfig;
  /** Who is logged in, or nobody. */
  account?: Account | null;
  /** Closes the session of the account. A page without settings has no use for it. */
  logOut?: () => Promise<void>;
  mascot: Mascot;
  /** IDs of the files that the ring shows, the last one first. */
  ids?: readonly string[];
  /** The other pages have a link to the home page. */
  home?: boolean;
  /** Turns the ring while something runs. */
  busy: boolean;
  /** What the panel is about, for a screen reader. */
  label: string;
  /** The content of the panel. */
  children: ComponentChildren;
}

/** The mascot, the title and one panel, with the links of the site below. Its middle is the one of the window, scroll bar included. */
export function Page({
  config,
  account = null,
  logOut = () => Promise.resolve(),
  mascot,
  ids = [],
  home = false,
  busy,
  label,
  children,
}: PageProps): VNode {
  return (
    <div data-mascot={mascot.key}>
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <main className="ml-[round(down,max(0px,(100vw-600px)/2),1px)] flex min-h-svh max-w-[600px] flex-col items-center px-4 pt-[round(down,max(12px,50svh-345px),1px)] pb-6 min-[480px]:pt-[round(down,max(12px,50svh-390px),1px)]">
        <Medallion mascot={mascot} ids={ids} turning={busy} />
        <h1
          translate={false}
          className="site-title w-even relative -mt-4 text-[5.375rem] min-[360px]:text-[8.0625rem] min-[480px]:-mt-6 min-[480px]:text-[10.75rem]"
        >
          dxd
        </h1>
        <p className="pixel-16 text-accent-ink w-even mt-3 font-bold min-[480px]:mt-4">
          Kawaii encrypted file hosting~
        </p>
        <section
          aria-label={label}
          className="border-ink bg-paper mt-4 w-full border-2 p-4 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)] min-[480px]:mt-5 min-[480px]:p-5"
        >
          {children}
        </section>
        <div className="mt-8 max-w-full">
          {config && (
            <SiteLinks config={config} loggedIn={account !== null} logOut={logOut} home={home} />
          )}
        </div>
      </main>
    </div>
  );
}
