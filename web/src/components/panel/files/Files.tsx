import { Link, useNavigate } from "@tanstack/react-router";
import { type ReactElement, type ReactNode, useCallback, useRef } from "react";
import { FileRows } from "@/components/panel/files/FileRows";
import { FileWindow } from "@/components/panel/files/FileWindow";
import { ListView } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { MenuLink } from "@/components/panel/MenuLink";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { SearchField } from "@/components/panel/SearchField";
import { SelectionBar, SelectionFoot } from "@/components/panel/SelectionBar";
import { ABOVE, type FILE_ACTIONS, type OpenWindow } from "@/components/panel/window/actions";
import { useWindow } from "@/components/panel/window/useWindow";
import { isMedia } from "@/library/media";
import type { Library, ListedFile, ListQuery } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import { useSelection } from "@/library/useSelection";

type Action = keyof typeof FILE_ACTIONS;

interface FilesProps {
  library: Library;
  /** The window above the list. */
  opened: OpenWindow<Action> | undefined;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** The files that the account sent. */
export function Files({
  library,
  opened,
  query: { page, search },
  onQuery,
}: FilesProps): ReactElement {
  const { refresh, say } = usePanel();
  const list = useLoad(
    useCallback((signal) => library.files({ page, search }, signal), [library, page, search]),
  );
  const selection = useSelection(`${page} ${search}`);
  const heading = useRef<HTMLHeadingElement>(null);
  const navigate = useNavigate();
  const toPage = (): Promise<void> =>
    navigate({ to: "/files", search: true, replace: true, resetScroll: false });
  const { close, finish } = useWindow(opened !== undefined, heading, toPage);

  const visible = list.state.status === "ready" ? list.state.value.items : [];
  const chosen = visible.filter(({ id }) => selection.chosen.has(id));
  const actions = [
    { label: "Add to an album", onClick: () => openForChosen("album") },
    { label: "Delete", onClick: () => openForChosen("delete") },
  ];

  function openForChosen(action: Action): Promise<void> {
    return navigate({ to: "/files/$action/{-$item}", params: { action }, ...ABOVE });
  }

  function done(message: string): void {
    finish();
    selection.stop();
    list.reload();
    refresh();
    say(message);
  }

  function menuOf({ id: item, visibility, ...file }: ListedFile): ReactNode {
    const link = (action: Action, label: string): ReactElement => (
      <MenuLink
        to="/files/$action/{-$item}"
        params={{ action, item }}
        danger={action === "delete"}
        {...ABOVE}
      >
        {label}
      </MenuLink>
    );
    return (
      <>
        {isMedia(file) && link("album", "Add to an album")}
        {link("rename", "Rename")}
        {visibility === "private"
          ? link("public", "Make public")
          : link("password", "Add a password")}
        {link("delete", "Delete")}
      </>
    );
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
      {opened && list.state.status === "ready" && (
        <FileWindow
          key={`${opened.action} ${opened.item}`}
          opened={opened}
          visible={visible}
          chosen={chosen}
          library={library}
          onDone={done}
          onClose={close}
          toPage={toPage}
        />
      )}
    </>
  );
}
