import type { ReactElement } from "react";
import { buttonLook } from "@/components/buttonLook";
import { SIZE } from "@/components/form/size";
import type { SharedFile } from "@/library/types";

interface FileLinksProps {
  file: SharedFile;
  /** The address of the content. */
  url: string;
}

/** The links to the content of a file. Only a file that browsers show has one to open it. */
export function FileLinks({ file, url }: FileLinksProps): ReactElement {
  const saved = new URL(url);
  saved.searchParams.set("download", "1");
  return (
    <>
      <p className="mt-2">{noteOf(file)}</p>
      <div className="mt-4 grid gap-3">
        {file.inline && (
          <a
            href={url}
            target="_blank"
            rel="noopener"
            className={`${buttonLook("main")} pixel-16 ${SIZE}`}
          >
            <span className="w-even">Open</span>
          </a>
        )}
        <a
          href={saved.href}
          className={`${buttonLook(file.inline ? "other" : "main")} pixel-16 ${SIZE}`}
        >
          <span className="w-even">Download</span>
        </a>
      </div>
    </>
  );
}

function noteOf({ visibility, inline }: SharedFile): string {
  if (visibility === "public") {
    return "This file is public.";
  }
  return inline
    ? "These links expire 5 minutes after their last use."
    : "This link expires 5 minutes after its last use.";
}
