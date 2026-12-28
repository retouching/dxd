import type { ReactElement } from "react";
import type { SiteAlbum, SiteContent } from "@/admin/content";
import { Access } from "@/components/panel/Access";
import { OwnerLink, SiteList, type SiteListProps } from "@/components/panel/admin/content/SiteList";
import { FileLink } from "@/components/panel/files/FileRows";
import type { Column } from "@/components/panel/Rows";
import { formatCount } from "@/upload/format";

const COLUMNS: readonly Column<SiteAlbum>[] = [
  { title: "From", value: ({ account }) => <OwnerLink {...account} /> },
  { title: "Files", end: true, value: ({ file_count: count }) => count },
  { title: "Who can open", value: ({ visibility }) => <Access visibility={visibility} /> },
];

/** The server only sends albums in a list. */
function findNothing(): Promise<never> {
  return Promise.reject(new Error("This album is not on this page of the list."));
}

/** Every album of the site. */
export function AllAlbums({
  content,
  ...list
}: SiteListProps & { content: SiteContent }): ReactElement {
  return (
    <SiteList
      {...list}
      title="Everyone's albums"
      to="/admin/albums"
      one="album"
      load={content.albums}
      find={findNothing}
      name={({ name, url }) => <FileLink name={name} url={url} />}
      summary={({ file_count: count, visibility, account }) =>
        `${formatCount(count, "file")}, ${visibility}, from ${account.username}`
      }
      columns={COLUMNS}
      consequence="Its link stops working at once. The files stay online."
      remove={content.deleteAlbum}
    />
  );
}
