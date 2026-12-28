import { Link, useNavigate } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { CopySquare } from "@/components/panel/CopySquare";
import { ListView } from "@/components/panel/ListView";
import { MenuLink } from "@/components/panel/MenuLink";
import { PageHead } from "@/components/panel/PageHead";
import { RowMenu } from "@/components/panel/RowMenu";
import { type Column, Rows } from "@/components/panel/Rows";
import { SearchField } from "@/components/panel/SearchField";
import { useListPage } from "@/components/panel/useListPage";
import { ABOVE } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import type { ListQuery, LoadList } from "@/library/types";

export interface SiteListProps {
  /** The ID of the item that a window asks to delete. */
  deleting: string | undefined;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

interface Named {
  id: string;
  name: string;
}

interface SiteItem extends Named {
  url: string;
}

interface SiteListOptions<Item extends SiteItem> extends SiteListProps {
  title: string;
  /** The address of the list. */
  to: "/admin/files" | "/admin/albums";
  /** What the items are, such as "file". */
  one: string;
  load: LoadList<Item>;
  /** Finds an item that is not on the page. */
  find: (id: string, signal: AbortSignal) => Promise<Named>;
  picture?: (item: Item) => ReactNode;
  name: (item: Item) => ReactNode;
  summary: (item: Item) => string;
  columns: readonly Column<Item>[];
  /** What happens after a deletion. */
  consequence: string;
  remove: (id: string) => Promise<void>;
}

/** The files or the albums of everyone. An admin can only delete them. */
export function SiteList<Item extends SiteItem>({
  title,
  to,
  one,
  deleting,
  query,
  onQuery,
  load,
  find,
  consequence,
  remove,
  ...rows
}: SiteListOptions<Item>): ReactElement {
  const { search } = query;
  const navigate = useNavigate();
  const { list, visible, heading, close, done } = useListPage({
    load,
    query,
    opened: deleting !== undefined,
    toPage: () => navigate({ to, search: true, replace: true, resetScroll: false }),
  });
  return (
    <>
      <PageHead
        title={title}
        heading={heading}
        search={
          <SearchField
            label="Search by name"
            value={search}
            onSearch={(next) => onQuery({ page: 1, search: next })}
          />
        }
      />
      <ListView
        load={list}
        onPage={(next) => onQuery({ page: next, search })}
        empty={search ? `No ${one} has “${search}” in its name.` : `This site has no ${one} yet.`}
      >
        {(items) => (
          <Rows
            {...rows}
            label={title}
            title="Name"
            items={items}
            actions={({ id, name, url }) => (
              <>
                <CopySquare name={name} url={url} />
                <RowMenu name={`More for ${name}`}>
                  <MenuLink to={`${to}/delete/$item`} params={{ item: id }} danger {...ABOVE}>
                    Delete
                  </MenuLink>
                </RowMenu>
              </>
            )}
          />
        )}
      </ListView>
      {deleting !== undefined && visible && (
        <Subject<Named>
          key={deleting}
          item={visible.find(({ id }) => id === deleting)}
          load={(signal) => find(deleting, signal)}
          onClose={close}
        >
          {({ id, name }) => (
            <ConfirmDialog
              title={`Delete ${name}?`}
              text={consequence}
              button="Delete"
              running="Deleting…"
              action={async () => {
                await remove(id);
                done(`The ${one} is deleted.`);
              }}
              onClose={close}
            />
          )}
        </Subject>
      )}
    </>
  );
}

/** The account that has an item. */
export function OwnerLink({ id, username }: { id: string; username: string }): ReactElement {
  return (
    <Link
      to="/admin/accounts/$account"
      params={{ account: id }}
      className="hover:text-accent-dark hover:underline"
    >
      {username}
    </Link>
  );
}
