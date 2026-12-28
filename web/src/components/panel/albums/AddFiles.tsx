import type { VNode } from "preact";
import { useCallback, useState } from "preact/hooks";
import { Dialog } from "@/components/panel/Dialog";
import { Loaded, NoItem } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { Pager } from "@/components/panel/Pager";
import { SearchField } from "@/components/panel/SearchField";
import { Thumbnail } from "@/components/panel/Thumbnail";
import { useAction } from "@/components/useAction";
import { isMedia } from "@/library/media";
import type { Album, Library, ListQuery } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatCount, formatSize } from "@/upload/format";

const MOST = 100; // the API takes no more in one request

interface AddFilesProps {
  album: Album;
  library: Library;
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Chooses files of the account for an album. What is chosen stays so on the other pages of the list. */
export function AddFiles({ album, library, onDone, onClose }: AddFilesProps): VNode {
  const [query, setQuery] = useState<ListQuery>({ page: 1, search: "" });
  const [chosen, setChosen] = useState<ReadonlySet<string>>(new Set());
  const list = useLoad(useCallback((signal) => library.files(query, signal), [library, query]));
  const { running, problem, run } = useAction();
  const full = chosen.size >= MOST;

  const turn = (page: number): void => setQuery({ ...query, page });

  function toggle(id: string): void {
    const next = new Set(chosen);
    if (!next.delete(id)) {
      next.add(id);
    }
    setChosen(next);
  }

  return (
    <Dialog title={`Add files to ${album.name}`} wide onClose={onClose}>
      <div className="mt-3 grid gap-2">
        <SearchField
          label="Search your files"
          value={query.search}
          onSearch={(search) => setQuery({ page: 1, search })}
        />
        <Loaded load={list}>
          {(page) =>
            page.items.length === 0 ? (
              <NoItem
                page={page}
                onPage={turn}
                empty={
                  query.search
                    ? `No file has “${query.search}” in its name.`
                    : "This account has no file yet."
                }
              />
            ) : (
              <div className="grid gap-2">
                <ul key={page.number} aria-label="Your files" className="scroller max-h-[45svh]">
                  {page.items.map((file) => {
                    const media = isMedia(file);
                    const checked = chosen.has(file.id);
                    return (
                      <li key={file.id} className="border-ink border-t-2 border-dotted">
                        <label
                          className={`flex items-center gap-2.5 px-1 py-1.5 ${media ? "hover:bg-tile" : "cursor-default opacity-60"} ${checked ? "bg-tile marked" : ""}`}
                        >
                          <input
                            type="checkbox"
                            checked={checked}
                            disabled={!media || (full && !checked)}
                            onChange={() => toggle(file.id)}
                            className="box"
                          />
                          <Thumbnail file={file} />
                          <span className="min-w-0">
                            <b className="line-clamp-2 wrap-anywhere">{file.name}</b>
                            <span className="block">
                              {media ? formatSize(file.size) : "Albums do not take this file"}
                            </span>
                          </span>
                        </label>
                      </li>
                    );
                  })}
                </ul>
                <Pager page={page} onPage={turn} />
              </div>
            )
          }
        </Loaded>
        <p role="alert" className="text-alert font-bold empty:hidden">
          {problem}
        </p>
        <div className="flex flex-wrap items-center justify-end gap-2">
          <p role="status" className="mr-auto">
            {full ? `${MOST} chosen, the most at once` : `${chosen.size} chosen`}
          </p>
          <button type="button" onClick={onClose} className={panelButton("other")}>
            Cancel
          </button>
          <button
            type="button"
            disabled={chosen.size === 0}
            aria-disabled={running}
            onClick={() =>
              run(async () => {
                await library.addToAlbum(album.id, [...chosen]);
                onDone(`${formatCount(chosen.size, "file")} added.`);
              })
            }
            className={panelButton("main")}
          >
            {running ? "Adding…" : "Add"}
          </button>
        </div>
      </div>
    </Dialog>
  );
}
