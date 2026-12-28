import { Link, useLocation } from "@tanstack/react-router";
import { type ReactElement, useId, useState } from "react";
import { storageUse } from "@/account/storage";
import type { Account } from "@/account/types";
import { Bar } from "@/components/Bar";
import { panelButton, tab } from "@/components/panel/look";
import type { CountedList, Counts } from "@/library/counts";
import { formatSize } from "@/upload/format";

interface Entry {
  to:
    | "/files"
    | "/albums"
    | "/account"
    | "/admin"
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
  { to: "/account", label: "Account" },
];

const ADMIN: readonly Entry[] = [
  { to: "/admin", label: "Overview" },
  { to: "/admin/accounts", label: "Accounts", count: "allAccounts" },
  { to: "/admin/files", label: "Everyone's files", count: "allFiles" },
  { to: "/admin/albums", label: "Everyone's albums", count: "allAlbums" },
  { to: "/admin/invites", label: "Invites", count: "invites" },
  { to: "/admin/blocks", label: "Blocked addresses", count: "blocks" },
  { to: "/admin/storages", label: "Storages" },
  { to: "/admin/pages", label: "Pages" },
  { to: "/admin/settings", label: "Settings" },
];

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
  const [openAt, setOpenAt] = useState<readonly string[]>([]); // another page closes the menu
  const open = openAt.includes(path);
  const administers = /^\/admin(\/|$)/.test(path) && account.role !== "user";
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
          onClick={() => setOpenAt(open ? [] : [path])}
          className={`${panelButton("other")} min-[960px]:hidden`}
        >
          Menu
        </button>
      </div>
      <nav
        id={id}
        aria-label="Panel"
        className={`${open ? "" : "max-[959px]:hidden"} min-[960px]:flex min-[960px]:min-h-0 min-[960px]:grow min-[960px]:flex-col`}
      >
        {!locked && account.role !== "user" && (
          <Sides admin={administers} onChoose={(to) => setOpenAt([path, to])} />
        )}
        {!locked && (
          <div className="tall:scroller py-1 min-[960px]:min-h-0">
            <Entries entries={administers ? ADMIN : OWN} counts={counts} />
          </div>
        )}
        <Foot account={account} onLogOut={onLogOut} />
      </nav>
    </>
  );
}

interface SidesProps {
  /** The pages for admins are the ones in the menu. */
  admin: boolean;
  /** The menu of a phone stays open. */
  onChoose: (to: string) => void;
}

/** Turns the menu of an admin between their own pages and the ones for admins. */
function Sides({ admin, onChoose }: SidesProps): ReactElement {
  const sides = [
    { to: "/files", label: "User", open: !admin },
    { to: "/admin", label: "Admin", open: admin },
  ] as const;
  return (
    <div className="border-ink grid shrink-0 grid-cols-2 gap-1.5 border-b-2 px-2.5 pt-1">
      {sides.map(({ to, label, open }) => (
        <Link
          key={to}
          to={to}
          aria-current={open ? "true" : undefined}
          onClick={() => onChoose(to)}
          className={tab(open)}
        >
          {label}
        </Link>
      ))}
    </div>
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
              activeOptions={{ includeSearch: false, exact: to === "/admin" }}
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

interface FootProps {
  account: Account;
  onLogOut: () => void;
}

/** Who is logged in, and the storage that the account uses. It stays at the bottom of every menu. */
function Foot({ account: { username, storage }, onLogOut }: FootProps): ReactElement {
  const use = storageUse(storage);
  const used = formatSize(storage.used);
  return (
    <div className="border-ink mt-auto grid shrink-0 gap-1.5 border-t-2 px-4 pt-1.5 pb-3">
      <div className="flex items-center justify-between gap-3">
        <b title={username} className="truncate">
          {username}
        </b>
        <button
          type="button"
          onClick={onLogOut}
          className="text-alert shrink-0 py-1.25 hover:underline pointer-coarse:py-2.5"
        >
          Log out
        </button>
      </div>
      <p className="flex flex-wrap justify-between gap-x-3">
        Storage
        <span className={`tabular-nums ${use?.level === "full" ? "text-alert" : ""}`}>
          {storage.limit === null ? used : `${used} of ${formatSize(storage.limit)}`}
        </span>
      </p>
      {use && <Bar percent={use.percent} level={use.level} />}
    </div>
  );
}
