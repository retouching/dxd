import type { ReactElement } from "react";
import { buttonLook } from "@/components/buttonLook";
import { SIZE } from "@/components/form/size";

interface FileLinksProps {
  /** The address of the content. */
  url: string;
  /** Who can use the links, and for how long. */
  note: string;
}

export function FileLinks({ url, note }: FileLinksProps): ReactElement {
  const saved = new URL(url);
  saved.searchParams.set("download", "1");
  return (
    <>
      <p className="mt-2">{note}</p>
      <div className="mt-4 grid gap-3">
        <a
          href={url}
          target="_blank"
          rel="noopener"
          className={`${buttonLook("main")} pixel-16 ${SIZE}`}
        >
          <span className="w-even">Open</span>
        </a>
        <a href={saved.href} className={`${buttonLook("other")} pixel-16 ${SIZE}`}>
          <span className="w-even">Download</span>
        </a>
      </div>
    </>
  );
}
