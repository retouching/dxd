import { Access } from "@/components/panel/Access";
import type { Column } from "@/components/panel/Rows";
import type { ListedFile } from "@/library/types";
import { formatEnd, formatShortDate, formatSize } from "@/upload/format";

/** What the lists of the files of one account say about each file. */
export const FILE_COLUMNS: readonly Column<ListedFile>[] = [
  { title: "Size", end: true, value: ({ size }) => formatSize(size) },
  { title: "Who can open", value: ({ visibility }) => <Access visibility={visibility} /> },
  { title: "Online", value: ({ expires_at: end }) => formatEnd(end) },
];

/** The same, for a phone. */
export function summaryOfFile({ size, visibility, expires_at: end }: ListedFile): string {
  const access = visibility === "private" ? ", private" : "";
  return `${formatSize(size)}${access}, ${formatEnd(end, formatShortDate)}`;
}
