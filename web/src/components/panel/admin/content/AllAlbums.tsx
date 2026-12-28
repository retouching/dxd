import type { VNode } from "preact";
import { useMemo } from "preact/hooks";
import type { SiteAlbum, SiteContent } from "@/admin/content";
import { Access } from "@/components/panel/Access";
import { OwnerLink, SiteList, type SiteListProps } from "@/components/panel/admin/content/SiteList";
import { FileLink } from "@/components/panel/files/FileRows";
import type { Column } from "@/components/panel/Rows";
import { formatCount } from "@/upload/format";

const COLUMNS_OF_ACCOUNT: readonly Column<SiteAlbum>[] = [
  { title: "Files", end: true, value: ({ file_count: count }) => count },
  { title: "Who can open", value: ({ visibility }) => <Access visibility={visibility} /> },
];

const COLUMNS: readonly Column<SiteAlbum>[] = [
  { title: "From", value: ({ account }) => <OwnerLink kind="albums" {...account} /> },
  ...COLUMNS_OF_ACCOUNT,
];

/** The server only sends albums in a list. */
function findNothing(): Promise<never> {
  return Promise.reject(new Error("This album is not on this page of the list."));
}

function summaryOf({ file_count: count, visibility }: SiteAlbum): string {
  return `${formatCount(count, "file")}, ${visibility}`;
}

/** Every album of the site, or of one account. */
export function AllAlbums({ content, ...list }: SiteListProps & { content: SiteContent }): VNode {
  const account = list.scope.opened?.account.id;
  return (
    <SiteList
      {...list}
      kind="albums"
      load={useMemo(
        () => (account === undefined ? content.albums : content.albumsOf(account)),
        [content, account],
      )}
      find={findNothing}
      name={({ name, url }) => <FileLink name={name} url={url} />}
      summary={(album) =>
        account === undefined
          ? `${summaryOf(album)}, from ${album.account.username}`
          : summaryOf(album)
      }
      columns={account === undefined ? COLUMNS : COLUMNS_OF_ACCOUNT}
      consequence="Its link stops working at once. The files stay online."
      remove={content.deleteAlbum}
    />
  );
}
