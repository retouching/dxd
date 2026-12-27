import { type ReactElement, useCallback, useState } from "react";
import { Access } from "@/components/panel/Access";
import { AlbumForm } from "@/components/panel/albums/AlbumForm";
import { Dialog } from "@/components/panel/Dialog";
import { Loaded } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { SearchField } from "@/components/panel/SearchField";
import { useAction } from "@/components/useAction";
import { isMedia } from "@/library/media";
import type { Album, Library, ListedFile } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatCount } from "@/upload/format";

interface AddToAlbumProps {
  files: readonly ListedFile[];
  library: Library;
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Chooses the album of some files, or creates it. */
export function AddToAlbum({ files, library, onDone, onClose }: AddToAlbumProps): ReactElement {
  const [creating, setCreating] = useState(false);
  const media = files.filter(isMedia);
  const others = files.length - media.length;

  async function add({ id, name }: Album): Promise<void> {
    await library.addToAlbum(
      id,
      media.map((file) => file.id),
    );
    onDone(`${formatCount(media.length, "file")} added to ${name}.`);
  }

  const note = others > 0 && (
    <p className="mt-2 text-pretty">
      Albums only take images, videos and sounds.{" "}
      {media.length > 0 && `${formatCount(others, "chosen file")} will not be added.`}
    </p>
  );
  if (media.length === 0) {
    return (
      <Dialog title="Add to an album" onClose={onClose}>
        {note}
        <div className="mt-3 flex justify-end">
          <button type="button" onClick={onClose} className={panelButton("other")}>
            Close
          </button>
        </div>
      </Dialog>
    );
  }
  if (creating) {
    return (
      <AlbumForm create={library.createAlbum} onCreated={add} onClose={() => setCreating(false)} />
    );
  }
  return (
    <Dialog title={`Add ${formatCount(media.length, "file")} to an album`} onClose={onClose}>
      {note}
      <AlbumChoice library={library} choose={add} />
      <div className="mt-3 flex flex-wrap justify-end gap-2">
        <button
          type="button"
          onClick={() => setCreating(true)}
          className={`${panelButton("main")} mr-auto`}
        >
          Create an album
        </button>
        <button type="button" onClick={onClose} className={panelButton("other")}>
          Cancel
        </button>
      </div>
    </Dialog>
  );
}

interface AlbumChoiceProps {
  library: Library;
  choose: (album: Album) => Promise<void>;
}

/** One button per album. The search finds the ones that are not on the first page. */
function AlbumChoice({ library, choose }: AlbumChoiceProps): ReactElement {
  const [search, setSearch] = useState("");
  const list = useLoad(
    useCallback((signal) => library.albums({ page: 1, search }, signal), [library, search]),
  );
  const { problem, run } = useAction();
  return (
    <div className="mt-3 grid gap-2">
      <SearchField label="Search your albums" value={search} onSearch={setSearch} />
      <p role="alert" className="text-alert font-bold empty:hidden">
        {problem}
      </p>
      <div className="max-h-64 overflow-y-auto">
        <Loaded load={list}>
          {({ items }) =>
            items.length === 0 ? (
              <p className="border-ink border-t-2 border-dotted py-6 text-center">
                {search
                  ? `No album has “${search}” in its name.`
                  : "This account has no album yet."}
              </p>
            ) : (
              <ul aria-label="Albums">
                {items.map((album) => (
                  <li key={album.id} className="border-ink border-t-2 border-dotted">
                    <button
                      type="button"
                      onClick={() => run(() => choose(album))}
                      className="hover:bg-tile focus-visible:bg-tile flex w-full items-center justify-between gap-3 px-2 py-2 text-left focus-visible:shadow-none focus-visible:-outline-offset-2 pointer-coarse:min-h-10"
                    >
                      <b className="min-w-0 wrap-anywhere">{album.name}</b>
                      <span className="flex shrink-0 gap-3">
                        {album.visibility === "private" && <Access visibility="private" />}
                        <span>{formatCount(album.file_count, "file")}</span>
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            )
          }
        </Loaded>
      </div>
    </div>
  );
}
