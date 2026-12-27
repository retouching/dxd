import type { ReactElement } from "react";
import { Access } from "@/components/panel/Access";
import { CopySquare } from "@/components/panel/CopySquare";
import { type MenuItem, RowMenu } from "@/components/panel/RowMenu";
import { type Column, Rows } from "@/components/panel/Rows";
import { Thumbnail } from "@/components/panel/Thumbnail";
import type { ListedFile } from "@/library/types";
import type { Selection } from "@/library/useSelection";
import { formatEnd, formatShortDate, formatSize } from "@/upload/format";

const COLUMNS: readonly Column<ListedFile>[] = [
  { title: "Size", end: true, value: ({ size }) => formatSize(size) },
  { title: "Who can open", value: ({ visibility }) => <Access visibility={visibility} /> },
  { title: "Online", value: ({ expires_at: end }) => formatEnd(end) },
];

function summaryOf({ size, visibility, expires_at: end }: ListedFile): string {
  const access = visibility === "private" ? ", private" : "";
  return `${formatSize(size)}${access}, ${formatEnd(end, formatShortDate)}`;
}

interface FileRowsProps {
  label: string;
  files: readonly ListedFile[];
  selection?: Selection;
  /** The actions behind the button of a file. */
  menu: (file: ListedFile) => readonly MenuItem[];
}

export function FileRows({ label, files, selection, menu }: FileRowsProps): ReactElement {
  return (
    <Rows
      label={label}
      title="Name"
      items={files}
      picture={(file) => <Thumbnail file={file} />}
      name={({ name, url }) => <FileLink name={name} url={url} />}
      nameOf={({ name }) => name}
      summary={summaryOf}
      columns={COLUMNS}
      actions={(file) => (
        <>
          <CopySquare name={file.name} url={file.url} />
          <RowMenu name={`More for ${file.name}`} items={menu(file)} />
        </>
      )}
      {...(selection && { selection })}
    />
  );
}

/** The name of a file, which opens it. */
export function FileLink({ name, url }: { name: string; url: string }): ReactElement {
  return (
    <a
      href={url}
      target="_blank"
      rel="noreferrer"
      title={name}
      className="hover:text-accent-dark font-bold hover:underline max-[719px]:line-clamp-2 max-[719px]:wrap-anywhere min-[720px]:block min-[720px]:truncate"
    >
      {name}
    </a>
  );
}
