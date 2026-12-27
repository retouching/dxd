import { Link, useNavigate } from "@tanstack/react-router";
import { type ReactElement, useCallback, useRef } from "react";
import { AddFiles } from "@/components/panel/albums/AddFiles";
import { AlbumDialog } from "@/components/panel/albums/AlbumDialog";
import { AlbumMenu } from "@/components/panel/albums/AlbumMenu";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { CopySquare } from "@/components/panel/CopySquare";
import { FileRows } from "@/components/panel/files/FileRows";
import { Loaded, PageOf } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { MenuLink } from "@/components/panel/MenuLink";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { RowMenu } from "@/components/panel/RowMenu";
import { ABOVE, type ALBUM_ACTIONS, type OpenWindow } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import { useWindow } from "@/components/panel/window/useWindow";
import type { Library, OpenAlbum } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatCount } from "@/upload/format";

interface AlbumPageProps {
  library: Library;
  id: string;
  /** The window above the album. */
  window: OpenWindow<keyof typeof ALBUM_ACTIONS> | undefined;
  page: number;
  onPage: (page: number) => void;
}

/** One album of the account, with its files in the order they were added. */
export function AlbumPage({ library, id, window, page, onPage }: AlbumPageProps): ReactElement {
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
            window={window}
            onPage={onPage}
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

interface OpenedProps extends Pick<AlbumPageProps, "library" | "window" | "onPage"> {
  opened: OpenAlbum;
  onChange: () => void;
}

function Opened({
  library,
  opened: { album, files },
  window,
  onPage,
  onChange,
}: OpenedProps): ReactElement {
  const { refresh, say } = usePanel();
  const heading = useRef<HTMLHeadingElement>(null);
  const navigate = useNavigate();
  const { close, finish } = useWindow(window !== undefined, heading, () =>
    navigate({
      to: "/albums/$album",
      params: { album: album.id },
      search: true,
      replace: true,
      resetScroll: false,
    }),
  );

  function done(message: string): void {
    finish();
    onChange();
    refresh();
    say(message);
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
            <RowMenu name="More for the album">
              <AlbumMenu
                album={album}
                link={(action, label) => (
                  <MenuLink
                    to="/albums/$album/$action/{-$item}"
                    params={{ album: album.id, action }}
                    danger={action === "delete"}
                    {...ABOVE}
                  >
                    {label}
                  </MenuLink>
                )}
              />
            </RowMenu>
          </>
        }
      >
        <Link
          to="/albums/$album/$action/{-$item}"
          params={{ album: album.id, action: "add" }}
          {...ABOVE}
          className={panelButton("main")}
        >
          Add files
        </Link>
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
            menu={(file) => (
              <MenuLink
                to="/albums/$album/$action/{-$item}"
                params={{ album: album.id, action: "take-out", item: file.id }}
                {...ABOVE}
              >
                Take out of the album
              </MenuLink>
            )}
          />
        )}
      </PageOf>
      {window && (
        <AlbumWindow
          key={`${window.action} ${window.item}`}
          window={window}
          opened={{ album, files }}
          library={library}
          onDone={done}
          onDeleted={(message) => {
            refresh();
            say(message);
            return navigate({ to: "/albums", replace: true });
          }}
          onClose={close}
        />
      )}
    </>
  );
}

interface AlbumWindowProps {
  window: OpenWindow<keyof typeof ALBUM_ACTIONS>;
  opened: OpenAlbum;
  library: Library;
  onDone: (message: string) => void;
  onDeleted: (message: string) => void;
  onClose: () => void;
}

function AlbumWindow({
  window: { action, item = "" },
  opened: { album, files },
  onDeleted,
  ...dialog
}: AlbumWindowProps): ReactElement {
  const { library, onDone, onClose } = dialog;
  switch (action) {
    case "add":
      return <AddFiles album={album} {...dialog} />;
    case "take-out":
      return (
        <Subject
          item={files.items.find(({ id }) => id === item)}
          load={(signal) => library.file(item, signal)}
          onClose={onClose}
        >
          {({ name }) => (
            <ConfirmDialog
              title={`Take ${name} out?`}
              text="The file leaves this album. It stays online, in Files."
              button="Take it out"
              running="Taking it out…"
              action={async () => {
                await library.takeOutOfAlbum(album.id, item);
                onDone("The file is out of the album.");
              }}
              onClose={onClose}
            />
          )}
        </Subject>
      );
    case "delete":
      return <AlbumDialog action={action} album={album} {...dialog} onDone={onDeleted} />;
    default:
      return <AlbumDialog action={action} album={album} {...dialog} />;
  }
}
