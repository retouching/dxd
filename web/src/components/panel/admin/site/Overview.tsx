import { Link } from "@tanstack/react-router";
import { type ReactElement, type ReactNode, useId } from "react";
import { storageUse } from "@/account/storage";
import type { SiteControls, SiteStats, SiteStorage } from "@/admin/site";
import { Bar } from "@/components/Bar";
import { DailyUploads } from "@/components/panel/admin/site/DailyUploads";
import { type Share, Shares } from "@/components/panel/admin/site/Shares";
import { Loaded } from "@/components/panel/ListView";
import { PageBody } from "@/components/panel/PageBody";
import { PageHead } from "@/components/panel/PageHead";
import { CATEGORIES } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatCount, formatSize } from "@/upload/format";

const CATEGORY_NAMES = {
  image: "Images",
  video: "Videos",
  audio: "Sounds",
  document: "Documents",
  other: "Other files",
} as const;

/** The numbers of the site. */
export function Overview({ site }: { site: SiteControls }): ReactElement {
  return (
    <>
      <PageHead title="Overview" />
      <Loaded load={useLoad(site.stats)}>
        {({ version, storage, files, accounts, daily }) => (
          <PageBody>
            <div className="grid gap-x-8 gap-y-5 min-[720px]:grid-cols-2">
              <div className="grid min-w-0 content-start gap-5">
                <Part title="Storage">
                  <Storage storage={storage} />
                </Part>
                <Part title="Uploads per day">
                  <DailyUploads days={daily} />
                </Part>
              </div>
              <div className="grid min-w-0 content-start gap-5">
                <Part title="Files">
                  <Files files={files} />
                </Part>
                <Part title="Accounts">
                  <Accounts accounts={accounts} />
                </Part>
              </div>
            </div>
            <p className="border-ink mt-5 border-t-2 border-dotted pt-3">
              dxd {version}. The server counts again every minute.
            </p>
          </PageBody>
        )}
      </Loaded>
    </>
  );
}

function Part({ title, children }: { title: string; children: ReactNode }): ReactElement {
  const id = useId();
  return (
    <section
      aria-labelledby={id}
      className="border-ink grid gap-3 border-t-2 border-dotted pt-3 text-pretty"
    >
      <h2 id={id} className="font-bold">
        {title}
      </h2>
      {children}
    </section>
  );
}

function shareOf({ name, enabled, disk_free: free, disk_total: total }: SiteStorage): Share {
  const title = enabled ? name : `${name}, off`;
  return free === null || total === null
    ? { id: name, name: title, text: "Its disk does not answer", part: 0 }
    : {
        id: name,
        name: title,
        text: `${formatSize(free)} free of ${formatSize(total)}`,
        part: total === 0 ? 1 : 1 - free / total,
      };
}

function Storage({ storage }: Pick<SiteStats, "storage">): ReactElement {
  const { used, capacity, anonymous_used: anonymous, storages } = storage;
  const limit = capacity === 0 ? null : capacity; // no disk answers
  const use = storageUse({ used, limit });
  return (
    <>
      <div className="grid gap-1.5">
        <p>
          {formatSize(used)}
          {limit !== null && ` of ${formatSize(limit)}`}, with {formatSize(anonymous)} from people
          without an account
        </p>
        {use && <Bar percent={use.percent} level={use.level} />}
      </div>
      <Shares label="Disks" rows={storages.map(shareOf)} />
    </>
  );
}

function Files({ files }: Pick<SiteStats, "files">): ReactElement {
  const { total, private: hidden, permanent, categories } = files;
  const format = new Intl.NumberFormat("en").format;
  return (
    <>
      <p>
        {formatCount(total.count, "file")}, {format(hidden.count)} private and{" "}
        {format(permanent.count)} permanent
      </p>
      <Shares
        label="Types of files"
        rows={CATEGORIES.map((category) => {
          const { count, size } = categories[category];
          return {
            id: category,
            name: CATEGORY_NAMES[category],
            text: `${formatCount(count, "file")}, ${formatSize(size)}`,
            part: total.size === 0 ? 0 : size / total.size,
          };
        })}
      />
    </>
  );
}

function Accounts({ accounts }: Pick<SiteStats, "accounts">): ReactElement {
  const { total, blocked, banned } = accounts;
  const top = accounts.top.filter(({ storage_used: used }) => used > 0);
  const [first] = top;
  const format = new Intl.NumberFormat("en").format;
  return (
    <>
      <p>
        {formatCount(total, "account")}, {format(blocked)} with blocked uploads and {format(banned)}{" "}
        banned
      </p>
      <Shares
        label="Accounts that use the most storage"
        rows={top.map(({ id, username, storage_used: used }) => ({
          id,
          name: (
            <Link
              to="/admin/accounts/$account"
              params={{ account: id }}
              className="text-link hover:text-accent-dark underline pointer-coarse:py-2.5"
            >
              {username}
            </Link>
          ),
          text: formatSize(used),
          part: first?.storage_used ? used / first.storage_used : 0,
        }))}
      />
    </>
  );
}
