import type { ReactElement } from "react";
import { Icon } from "@/components/Icon";
import { Thumbnail } from "@/components/panel/Thumbnail";
import type { ListedFile } from "@/library/types";
import { formatSize } from "@/upload/format";

/** The files of an album, each one with its image. */
export function AlbumGrid({ files }: { files: readonly ListedFile[] }): ReactElement {
  return (
    <ul
      aria-label="Files"
      className="grid grid-cols-[repeat(auto-fill,minmax(112px,1fr))] gap-x-3 gap-y-4 min-[720px]:grid-cols-[repeat(auto-fill,minmax(160px,1fr))]"
    >
      {files.map((file) => (
        <li key={file.id}>
          <a
            href={file.url}
            target="_blank"
            rel="noreferrer"
            title={file.name}
            className="group block"
          >
            <Thumbnail file={file} large />
            <b className="group-hover:text-accent-dark mt-1.5 block truncate group-hover:underline">
              {file.name}
            </b>
            <span className="flex items-center gap-1.5">
              {file.visibility === "private" && <Icon name="lock" />}
              {file.visibility === "private"
                ? `Private, ${formatSize(file.size)}`
                : formatSize(file.size)}
            </span>
          </a>
        </li>
      ))}
    </ul>
  );
}
