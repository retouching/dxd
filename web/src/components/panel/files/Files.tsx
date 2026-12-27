import { Link } from "@tanstack/react-router";
import { type ReactElement, useCallback, useRef, useState } from "react";
import { type FileAction, FileDialog } from "@/components/panel/files/FileDialog";
import { FileRows } from "@/components/panel/files/FileRows";
import { ListView } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import type { MenuItem } from "@/components/panel/RowMenu";
import { SearchField } from "@/components/panel/SearchField";
import { SelectionBar, SelectionFoot } from "@/components/panel/SelectionBar";
import { isMedia } from "@/library/media";
import type { Library, ListedFile, ListQuery } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { useSelection } from "@/library/useSelection";

interface FilesProps {
  library: Library;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** The files that the account sent. */
export function Files({ library, query: { page, search }, onQuery }: FilesProps): ReactElement {
  const { refresh, say } = usePanel();
  const list = useLoad(
    useCallback((signal) => library.files({ page, search }, signal), [library, page, search]),
  );
  const selection = useSelection(`${page} ${search}`);
  const [action, setAction] = useState<FileAction>();
  const heading = useRef<HTMLHeadingElement>(null);

  const visible = list.state.status === "ready" ? list.state.value.items : [];
  const chosen = visible.filter(({ id }) => selection.chosen.has(id));
  const actions = [
    { label: "Add to an album", onClick: () => setAction({ name: "album", files: chosen }) },
    { label: "Delete", onClick: () => setAction({ name: "delete", files: chosen }) },
  ];

  function done(message: string): void {
    setAction(undefined);
    selection.stop();
    list.reload();
    refresh();
    say(message);
    heading.current?.focus(); // the row that had it can be gone
  }

  function menuOf(file: ListedFile): readonly MenuItem[] {
    const locked = file.visibility === "private";
    return [
      ...(isMedia(file)
        ? [
            {
              label: "Add to an album",
              onSelect: () => setAction({ name: "album", files: [file] }),
            },
          ]
        : []),
      { label: "Rename", onSelect: () => setAction({ name: "rename", file }) },
      locked
        ? { label: "Make public", onSelect: () => setAction({ name: "unlock", file }) }
        : { label: "Add a password", onSelect: () => setAction({ name: "lock", file }) },
      {
        label: "Delete",
        danger: true,
        onSelect: () => setAction({ name: "delete", files: [file] }),
      },
    ];
  }

  return (
    <>
      <PageHead
        title={
          selection.picking ? (
            <>
              <span className="max-[719px]:hidden">Files</span>
              <span className="min-[720px]:hidden">{chosen.length} chosen</span>
            </>
          ) : (
            "Files"
          )
        }
        heading={heading}
        search={
          <SearchField
            label="Search by name"
            value={search}
            onSearch={(next) => onQuery({ page: 1, search: next })}
          />
        }
        bar={
          selection.picking && (
            <SelectionBar count={chosen.length} actions={actions} onStop={selection.stop} />
          )
        }
      >
        {selection.picking ? (
          <button
            type="button"
            onClick={selection.stop}
            className={`${panelButton("other")} min-[720px]:hidden`}
          >
            Cancel
          </button>
        ) : (
          <>
            {visible.length > 0 && (
              <button
                type="button"
                onClick={selection.startPicking}
                className={`${panelButton("other")} min-[720px]:hidden`}
              >
                Select
              </button>
            )}
            <Link to="/" className={panelButton("main")}>
              Upload files
            </Link>
          </>
        )}
      </PageHead>
      <ListView
        load={list}
        onPage={(next) => onQuery({ page: next, search })}
        empty={search ? `No file has “${search}” in its name.` : "This account has no file yet."}
      >
        {(files) => <FileRows label="Files" files={files} selection={selection} menu={menuOf} />}
      </ListView>
      {selection.picking && (
        <>
          <div className="h-16 min-[720px]:hidden" />
          <SelectionFoot count={chosen.length} actions={actions} />
        </>
      )}
      {action && (
        <FileDialog
          action={action}
          library={library}
          onDone={done}
          onClose={() => setAction(undefined)}
        />
      )}
    </>
  );
}
