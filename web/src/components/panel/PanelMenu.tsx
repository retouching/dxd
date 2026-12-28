import { Link, useLocation } from "@tanstack/react-router";
import { type ReactElement, type ReactNode, useId, useState } from "react";
import { storageUse } from "@/account/storage";
import type { Account } from "@/account/types";
import { Bar } from "@/components/Bar";
import { panelButton } from "@/components/panel/look";
import type { CountedList, Counts } from "@/library/counts";
import { formatSize } from "@/upload/format";

interface Entry {
  to:
    | "/files"
    | "/albums"
    | "/account"
    | "/admin/accounts"
    | "/admin/files"
    | "/admin/albums"
    | "/admin/invites"
    | "/admin/blocks"
    | "/admin/storages"
    | "/admin/pages"
    | "/admin/settings";
  label: string;
  count?: CountedList;
}

const OWN: readonly Entry[] = [
  { to: "/files", label: "Files", count: "files" },
  { to: "/albums", label: "Albums", count: "albums" },
];

const ADMIN: readonly Entry[] = [
  { to: "/admin/accounts", label: "Accounts", count: "allAccounts" },
  { to: "/admin/files", label: "Everyone's files", count: "allFiles" },
  { to: "/admin/albums", label: "Everyone's albums", count: "allAlbums" },
  { to: "/admin/invites", label: "Invites", count: "invites" },
  { to: "/admin/blocks", label: "Blocked addresses", count: "blocks" },
  { to: "/admin/storages", label: "Storages" },
  { to: "/admin/pages", label: "Pages" },
  { to: "/admin/settings", label: "Settings" },
];

const ACCOUNT: readonly Entry[] = [{ to: "/account", label: "Account" }];

const ENTRY =
  "hover:bg-tile flex w-full justify-between gap-3 px-4 py-1.25 focus-visible:shadow-none focus-visible:-outline-offset-2 pointer-coarse:py-2.5";

interface PanelMenuProps {
  account: Account;
  counts: Counts;
  /** The account has no page yet. */
  locked: boolean;
  onLogOut: () => void;
}

export function PanelMenu({ account, counts, locked, onLogOut }: PanelMenuProps): ReactElement {
  const id = useId();
  const path = useLocation({ select: ({ pathname }) => pathname });
  const [openAt, setOpenAt] = useState<string>(); // another page closes the menu
  const open = openAt === path;
  return (
    <>
      <div className="flex items-center justify-between gap-3 py-2 pr-2.5 pl-3 min-[960px]:px-4 min-[960px]:pt-3 min-[960px]:pb-2.5">
        <Link to="/" translate="no" aria-label="dxd.moe, upload files" className="site-name">
          dxd.moe
        </Link>
        <button
          type="button"
          aria-expanded={open}
          aria-controls={id}
          onClick={() => setOpenAt(open ? undefined : path)}
          className={`${panelButton("other")} min-[960px]:hidden`}
        >
          Menu
        </button>
      </div>
      <nav
        id={id}
        aria-label="Panel"
        className={`pb-2 ${open ? "" : "max-[959px]:hidden"} min-[960px]:flex min-[960px]:min-h-0 min-[960px]:grow min-[960px]:flex-col`}
      >
        <div className="tall:overflow-y-auto min-[960px]:min-h-0 min-[960px]:grow">
          {!locked && <Entries entries={OWN} counts={counts} />}
          {!locked && account.role !== "user" && (
            <Section title="Admin">
              <Entries entries={ADMIN} counts={counts} />
            </Section>
          )}
        </div>
        <Section title={account.username}>
          {!locked && <Entries entries={ACCOUNT} counts={counts} />}
          <button type="button" onClick={onLogOut} className={`${ENTRY} text-alert`}>
            Log out
          </button>
        </Section>
        <Storage storage={account.storage} />
      </nav>
    </>
  );
}

interface EntriesProps {
  entries: readonly Entry[];
  counts: Counts;
}

function Entries({ entries, counts }: EntriesProps): ReactElement {
  return (
    <ul>
      {entries.map(({ to, label, count }) => {
        const total = count && counts[count];
        return (
          <li key={to}>
            <Link
              to={to}
              activeOptions={{ includeSearch: false }}
              className={`${ENTRY} aria-[current=page]:bg-accent-ink aria-[current=page]:text-paper aria-[current=page]:marked aria-[current=page]:font-bold`}
            >
              {label}
              {total !== undefined && (
                <span className="tabular-nums">{new Intl.NumberFormat("en").format(total)}</span>
              )}
            </Link>
          </li>
        );
      })}
    </ul>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }): ReactElement {
  return (
    <>
      <h2
        title={title}
        className="border-ink mt-2 shrink-0 truncate border-t-2 px-4 pt-2 pb-1 font-bold"
      >
        {title}
      </h2>
      {children}
    </>
  );
}

const LEVELS = { normal: "accent", high: "warning", full: "alert" } as const;

/** The storage that the account uses, below everything else. */
function Storage({ storage }: { storage: Account["storage"] }): ReactElement {
  const use = storageUse(storage);
  const used = formatSize(storage.used);
  return (
    <div className="border-ink mt-2 grid shrink-0 gap-1.5 border-t-2 px-4 pt-2.5 pb-2">
      <p className="flex flex-wrap justify-between gap-x-3">
        Storage
        <span className={`tabular-nums ${use?.level === "full" ? "text-alert" : ""}`}>
          {storage.limit === null ? used : `${used} of ${formatSize(storage.limit)}`}
        </span>
      </p>
      {use && <Bar percent={use.percent} color={LEVELS[use.level]} />}
    </div>
  );
}
