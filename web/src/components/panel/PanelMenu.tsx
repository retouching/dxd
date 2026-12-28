import { Link, useLocation } from "@tanstack/react-router";
import { type ReactElement, useId, useState } from "react";
import type { Account } from "@/account/types";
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
    | "/admin/blocks";
  label: string;
  count?: CountedList;
}

const OWN: readonly Entry[] = [
  { to: "/files", label: "Files", count: "files" },
  { to: "/albums", label: "Albums", count: "albums" },
  { to: "/account", label: "Account" },
];

const ADMIN: readonly Entry[] = [
  { to: "/admin/accounts", label: "Accounts", count: "allAccounts" },
  { to: "/admin/files", label: "Everyone's files", count: "allFiles" },
  { to: "/admin/albums", label: "Everyone's albums", count: "allAlbums" },
  { to: "/admin/invites", label: "Invites", count: "invites" },
  { to: "/admin/blocks", label: "Blocked addresses", count: "blocks" },
];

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
        className={`pb-2 ${open ? "" : "max-[959px]:hidden"} min-[960px]:block`}
      >
        {!locked && <Entries entries={OWN} counts={counts} />}
        {!locked && account.role !== "user" && (
          <>
            <h2 className="px-4 pt-3 pb-1 font-bold">Admin</h2>
            <Entries entries={ADMIN} counts={counts} />
          </>
        )}
        <Me account={account} onLogOut={onLogOut} />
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
              className="hover:bg-tile aria-[current=page]:bg-accent-ink aria-[current=page]:text-paper aria-[current=page]:marked flex justify-between gap-3 px-4 py-1.25 focus-visible:shadow-none focus-visible:-outline-offset-2 aria-[current=page]:font-bold pointer-coarse:py-2.5"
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

function Me({ account, onLogOut }: { account: Account; onLogOut: () => void }): ReactElement {
  const { used, limit } = account.storage;
  const text =
    limit === null ? `${formatSize(used)} used` : `${formatSize(used)} of ${formatSize(limit)}`;
  return (
    <div className="border-ink mx-4 mt-2 grid gap-1 border-t-2 border-dotted pt-2">
      <p>{text}</p>
      {limit !== null && (
        <div aria-hidden="true" className="border-ink flex h-4 border-2 bg-white">
          <span
            className="bg-accent marked"
            style={{ width: `${limit === 0 ? 100 : Math.min(100, (100 * used) / limit)}%` }}
          />
        </div>
      )}
      <p className="flex items-center justify-between gap-3">
        <b className="truncate" title={account.username}>
          {account.username}
        </b>
        <button
          type="button"
          onClick={onLogOut}
          className="text-link hover:text-accent-dark shrink-0 underline pointer-coarse:min-h-10"
        >
          Log out
        </button>
      </p>
    </div>
  );
}
