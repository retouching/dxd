import type { VNode } from "preact";
import { useMemo } from "preact/hooks";
import type { SiteContent, SiteFile } from "@/admin/content";
import { OwnerLink, SiteList, type SiteListProps } from "@/components/panel/admin/content/SiteList";
import { FILE_COLUMNS, summaryOfFile } from "@/components/panel/files/columns";
import { FileLink } from "@/components/panel/files/FileRows";
import type { Column } from "@/components/panel/Rows";
import { Thumbnail } from "@/components/panel/Thumbnail";
import { formatSize } from "@/upload/format";

const STORAGE: Column<SiteFile> = { title: "Storage", value: ({ storage }) => storage };

const COLUMNS: readonly Column<SiteFile>[] = [
  {
    title: "From",
    value: ({ sender }) =>
      "ip" in sender ? sender.ip : <OwnerLink kind="files" {...sender.account} />,
  },
  { title: "Size", end: true, value: ({ size }) => formatSize(size) },
  STORAGE,
];

const COLUMNS_OF_ACCOUNT: readonly Column<SiteFile>[] = [...FILE_COLUMNS, STORAGE];

function summaryOf({ size, sender }: SiteFile): string {
  return `${formatSize(size)}, from ${"ip" in sender ? sender.ip : sender.account.username}`;
}

/** Every file of the site, or of one account. */
export function AllFiles({ content, ...list }: SiteListProps & { content: SiteContent }): VNode {
  const account = list.scope.opened?.account.id;
  return (
    <SiteList
      {...list}
      kind="files"
      load={useMemo(
        () => (account === undefined ? content.files : content.filesOf(account)),
        [content, account],
      )}
      find={content.file}
      picture={(file) => <Thumbnail file={file} />}
      name={({ name, url }) => <FileLink name={name} url={url} />}
      summary={account === undefined ? summaryOf : summaryOfFile}
      columns={account === undefined ? COLUMNS : COLUMNS_OF_ACCOUNT}
      consequence="Its link stops working at once. The file cannot be restored."
      remove={content.deleteFile}
    />
  );
}
