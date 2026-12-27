import { Link, useNavigate } from "@tanstack/react-router";
import { type ReactElement, useCallback, useRef } from "react";
import { Access } from "@/components/panel/Access";
import { AlbumDialog } from "@/components/panel/albums/AlbumDialog";
import { AlbumForm } from "@/components/panel/albums/AlbumForm";
import { AlbumMenu } from "@/components/panel/albums/AlbumMenu";
import { CopySquare } from "@/components/panel/CopySquare";
import { ListView } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { MenuLink } from "@/components/panel/MenuLink";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { RowMenu } from "@/components/panel/RowMenu";
import { type Column, Rows } from "@/components/panel/Rows";
import { SearchField } from "@/components/panel/SearchField";
import { ABOVE, type ALBUMS_ACTIONS, type OpenWindow } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import { useWindow } from "@/components/panel/window/useWindow";
import type { Album, Library, ListQuery } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatCount } from "@/upload/format";

const COLUMNS: readonly Column<Album>[] = [
  { title: "Files", end: true, value: ({ file_count: count }) => count },
  { title: "Who can open", value: ({ visibility }) => <Access visibility={visibility} /> },
];

type Action = keyof typeof ALBUMS_ACTIONS;

interface AlbumsProps {
  library: Library;
  /** The window above the list. */
  opened: OpenWindow<Action> | undefined;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** The albums of the account. */
export function Albums({
  library,
  opened,
  query: { page, search },
  onQuery,
}: AlbumsProps): ReactElement {
  const { refresh, say } = usePanel();
  const list = useLoad(
    useCallback((signal) => library.albums({ page, search }, signal), [library, page, search]),
  );
  const heading = useRef<HTMLHeadingElement>(null);
  const navigate = useNavigate();
  const { close, finish } = useWindow(opened !== undefined, heading, () =>
    navigate({ to: "/albums", search: true, replace: true, resetScroll: false }),
  );
  const visible = list.state.status === "ready" ? list.state.value.items : undefined;

  return (
    <>
      <PageHead
        title="Albums"
        heading={heading}
        search={
          <SearchField
            label="Search by name"
            value={search}
            onSearch={(next) => onQuery({ page: 1, search: next })}
          />
        }
      >
        <Link
          to="/albums/$action/{-$item}"
          params={{ action: "new" }}
          {...ABOVE}
          className={panelButton("main")}
        >
          Create an album
        </Link>
      </PageHead>
      <ListView
        load={list}
        onPage={(next) => onQuery({ page: next, search })}
        empty={
          search
            ? `No album has “${search}” in its name.`
            : "This account has no album yet. An album puts images, videos and sounds behind one link."
        }
      >
        {(albums) => (
          <Rows
            label="Albums"
            title="Name"
            items={albums}
            name={({ id, name }) => (
              <Link
                to="/albums/$album"
                params={{ album: id }}
                title={name}
                className="hover:text-accent-dark font-bold hover:underline max-[719px]:line-clamp-2 max-[719px]:wrap-anywhere min-[720px]:block min-[720px]:truncate"
              >
                {name}
              </Link>
            )}
            summary={({ file_count: count, visibility }) =>
              `${formatCount(count, "file")}, ${visibility}`
            }
            columns={COLUMNS}
            actions={(album) => (
              <>
                <CopySquare name={album.name} url={album.url} />
                <RowMenu name={`More for ${album.name}`}>
                  <AlbumMenu
                    album={album}
                    link={(action, label) => (
                      <MenuLink
                        to="/albums/$action/{-$item}"
                        params={{ action, item: album.id }}
                        danger={action === "delete"}
                        {...ABOVE}
                      >
                        {label}
                      </MenuLink>
                    )}
                  />
                </RowMenu>
              </>
            )}
          />
        )}
      </ListView>
      {opened && visible && (
        <AlbumsWindow
          key={`${opened.action} ${opened.item}`}
          opened={opened}
          visible={visible}
          library={library}
          onCreated={({ id }) => {
            refresh();
            return navigate({ to: "/albums/$album", params: { album: id }, replace: true });
          }}
          onDone={(message) => {
            finish();
            list.reload();
            refresh();
            say(message);
          }}
          onClose={close}
        />
      )}
    </>
  );
}

interface AlbumsWindowProps {
  opened: OpenWindow<Action>;
  /** The albums that the page shows. */
  visible: readonly Album[];
  library: Library;
  onCreated: (album: Album) => void;
  onDone: (message: string) => void;
  onClose: () => void;
}

function AlbumsWindow({
  opened: { action, item = "" },
  visible,
  library,
  onCreated,
  onDone,
  onClose,
}: AlbumsWindowProps): ReactElement {
  if (action === "new") {
    return <AlbumForm create={library.createAlbum} onCreated={onCreated} onClose={onClose} />;
  }
  return (
    <Subject
      item={visible.find(({ id }) => id === item)}
      load={async (signal) => (await library.album(item, 1, signal)).album}
      onClose={onClose}
    >
      {(album) => (
        <AlbumDialog
          action={action}
          album={album}
          library={library}
          onDone={onDone}
          onClose={onClose}
        />
      )}
    </Subject>
  );
}
