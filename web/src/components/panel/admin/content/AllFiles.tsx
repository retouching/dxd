import type { ReactElement } from "react";
import type { SiteContent, SiteFile } from "@/admin/content";
import { OwnerLink, SiteList, type SiteListProps } from "@/components/panel/admin/content/SiteList";
import { FileLink } from "@/components/panel/files/FileRows";
import type { Column } from "@/components/panel/Rows";
import { Thumbnail } from "@/components/panel/Thumbnail";
import { formatSize } from "@/upload/format";

const COLUMNS: readonly Column<SiteFile>[] = [
  {
    title: "From",
    value: ({ sender }) => ("ip" in sender ? sender.ip : <OwnerLink {...sender.account} />),
  },
  { title: "Size", end: true, value: ({ size }) => formatSize(size) },
  { title: "Storage", value: ({ storage }) => storage },
];

/** Every file of the site. */
export function AllFiles({
  content,
  ...list
}: SiteListProps & { content: SiteContent }): ReactElement {
  return (
    <SiteList
      {...list}
      title="Everyone's files"
      to="/admin/files"
      one="file"
      load={content.files}
      find={content.file}
      picture={(file) => <Thumbnail file={file} />}
      name={({ name, url }) => <FileLink name={name} url={url} />}
      summary={({ size, sender }) =>
        `${formatSize(size)}, from ${"ip" in sender ? sender.ip : sender.account.username}`
      }
      columns={COLUMNS}
      consequence="Its link stops working at once. The file cannot be restored."
      remove={content.deleteFile}
    />
  );
}
