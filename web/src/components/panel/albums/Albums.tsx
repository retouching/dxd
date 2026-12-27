import { Link } from "@tanstack/react-router";
import { type ReactElement, useCallback, useRef, useState } from "react";
import { Access } from "@/components/panel/Access";
import { AlbumDialog } from "@/components/panel/albums/AlbumDialog";
import { AlbumForm } from "@/components/panel/albums/AlbumForm";
import { type AlbumAction, albumMenu } from "@/components/panel/albums/albumMenu";
import { CopySquare } from "@/components/panel/CopySquare";
import { ListView } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { RowMenu } from "@/components/panel/RowMenu";
import { type Column, Rows } from "@/components/panel/Rows";
import { SearchField } from "@/components/panel/SearchField";
import type { Album, Library, ListQuery } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { formatCount } from "@/upload/format";

const COLUMNS: readonly Column<Album>[] = [
  { title: "Files", end: true, value: ({ file_count: count }) => count },
  { title: "Who can open", value: ({ visibility }) => <Access visibility={visibility} /> },
];

interface AlbumsProps {
  library: Library;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
  /** Goes to the page of an album. */
  onOpen: (id: string) => void;
}

/** The albums of the account. */
export function Albums({
  library,
  query: { page, search },
  onQuery,
  onOpen,
}: AlbumsProps): ReactElement {
  const { refresh, say } = usePanel();
  const list = useLoad(
    useCallback((signal) => library.albums({ page, search }, signal), [library, page, search]),
  );
  const [action, setAction] = useState<AlbumAction | "create">();
  const heading = useRef<HTMLHeadingElement>(null);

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
        <button type="button" onClick={() => setAction("create")} className={panelButton("main")}>
          Create an album
        </button>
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
                <RowMenu name={`More for ${album.name}`} items={albumMenu(album, setAction)} />
              </>
            )}
          />
        )}
      </ListView>
      {action === "create" && (
        <AlbumForm
          create={library.createAlbum}
          onCreated={({ id }) => {
            refresh();
            onOpen(id);
          }}
          onClose={() => setAction(undefined)}
        />
      )}
      {action && action !== "create" && (
        <AlbumDialog
          action={action}
          library={library}
          onDone={(message) => {
            setAction(undefined);
            list.reload();
            refresh();
            say(message);
            heading.current?.focus();
          }}
          onClose={() => setAction(undefined)}
        />
      )}
    </>
  );
}
