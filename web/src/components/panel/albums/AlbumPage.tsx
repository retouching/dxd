import { Link } from "@tanstack/react-router";
import { type ReactElement, useCallback, useRef, useState } from "react";
import { AddFiles } from "@/components/panel/albums/AddFiles";
import { AlbumDialog } from "@/components/panel/albums/AlbumDialog";
import { type AlbumAction, albumMenu } from "@/components/panel/albums/albumMenu";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { CopySquare } from "@/components/panel/CopySquare";
import { FileRows } from "@/components/panel/files/FileRows";
import { Loaded, PageOf } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { RowMenu } from "@/components/panel/RowMenu";
import type { Library, ListedFile, OpenAlbum } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatCount } from "@/upload/format";

type PageAction = AlbumAction | { name: "add" } | { name: "take out"; file: ListedFile };

interface AlbumPageProps {
  library: Library;
  id: string;
  page: number;
  onPage: (page: number) => void;
  /** Goes back to the list, when the album is deleted. */
  onLeave: () => void;
}

/** One album of the account, with its files in the order they were added. */
export function AlbumPage({ library, id, page, onPage, onLeave }: AlbumPageProps): ReactElement {
  const load = useLoad(
    useCallback((signal) => library.album(id, page, signal), [library, id, page]),
  );
  return (
    <>
      {load.state.status !== "ready" && (
        <div className="mb-2.5">
          <Back />
        </div>
      )}
      <Loaded load={load}>
        {(opened) => (
          <Opened
            library={library}
            opened={opened}
            onPage={onPage}
            onLeave={onLeave}
            onChange={load.reload}
          />
        )}
      </Loaded>
    </>
  );
}

function Back(): ReactElement {
  return (
    <Link
      to="/albums"
      className="text-link hover:text-accent-dark inline-flex items-center underline pointer-coarse:min-h-10"
    >
      ← All albums
    </Link>
  );
}

interface OpenedProps extends Pick<AlbumPageProps, "library" | "onPage" | "onLeave"> {
  opened: OpenAlbum;
  onChange: () => void;
}

function Opened({
  library,
  opened: { album, files },
  onPage,
  onLeave,
  onChange,
}: OpenedProps): ReactElement {
  const { refresh, say } = usePanel();
  const [action, setAction] = useState<PageAction>();
  const heading = useRef<HTMLHeadingElement>(null);
  const close = (): void => setAction(undefined);

  function done(message: string): void {
    close();
    onChange();
    refresh();
    say(message);
    heading.current?.focus();
  }

  return (
    <>
      <PageHead
        title={album.name}
        heading={heading}
        back={<Back />}
        tools={
          <>
            <CopySquare name={album.name} url={album.url} />
            <RowMenu name="More for the album" items={albumMenu(album, setAction)} />
          </>
        }
      >
        <button
          type="button"
          onClick={() => setAction({ name: "add" })}
          className={panelButton("main")}
        >
          Add files
        </button>
      </PageHead>
      <p className="-mt-1 mb-3">
        {formatCount(files.total, "file")}, {album.visibility}
      </p>
      <PageOf
        page={files}
        onPage={onPage}
        empty="This album is empty. Add images, videos or sounds that you uploaded."
      >
        {(items) => (
          <FileRows
            label="Files of the album"
            files={items}
            menu={(file) => [
              {
                label: "Take out of the album",
                onSelect: () => setAction({ name: "take out", file }),
              },
            ]}
          />
        )}
      </PageOf>
      {action?.name === "add" && (
        <AddFiles album={album} library={library} onDone={done} onClose={close} />
      )}
      {action?.name === "take out" && (
        <ConfirmDialog
          title={`Take ${action.file.name} out?`}
          text="The file leaves this album. It stays online, in Files."
          button="Take it out"
          running="Taking it out…"
          action={async () => {
            await library.takeOutOfAlbum(album.id, action.file.id);
            done("The file is out of the album.");
          }}
          onClose={close}
        />
      )}
      {action && "album" in action && (
        <AlbumDialog
          action={action}
          library={library}
          onDone={(message, { name }) => {
            if (name === "delete") {
              refresh();
              say(message);
              onLeave();
            } else {
              done(message);
            }
          }}
          onClose={close}
        />
      )}
    </>
  );
}
