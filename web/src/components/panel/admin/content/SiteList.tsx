import type { ComponentChildren, VNode } from "preact";
import type { SiteAccount } from "@/admin/accounts";
import type { Owner } from "@/admin/content";
import type { OpenedAccount } from "@/components/panel/admin/accounts/openedAccount";
import { ChooseAccount } from "@/components/panel/admin/content/ChooseAccount";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { CopySquare } from "@/components/panel/CopySquare";
import { ListView } from "@/components/panel/ListView";
import { panelButton } from "@/components/panel/look";
import { MenuLink } from "@/components/panel/MenuLink";
import { PageHead } from "@/components/panel/PageHead";
import { RowMenu } from "@/components/panel/RowMenu";
import { type Column, Rows } from "@/components/panel/Rows";
import { SearchField } from "@/components/panel/SearchField";
import { useListPage } from "@/components/panel/useListPage";
import { ABOVE, CLOSED } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import type { LoadList } from "@/library/types";
import type { ListControls } from "@/library/useListQuery";
import { Link } from "@/router/Link";
import { useRouter } from "@/router/routerContext";

/** Whose items a list shows: the ones of an account whose page is open, or the ones of everyone. */
type Scope =
  | { opened: OpenedAccount }
  | {
      opened?: never;
      accounts: LoadList<SiteAccount>;
      /** The window that chooses an account is open. */
      choosing: boolean;
    };

export interface SiteListProps extends ListControls {
  scope: Scope;
  /** The ID of the item that a window asks to delete. */
  deleting: string | undefined;
}

interface Named {
  id: string;
  name: string;
}

interface SiteItem extends Named {
  url: string;
}

interface SiteListOptions<Item extends SiteItem> extends SiteListProps {
  kind: "files" | "albums";
  load: LoadList<Item>;
  /** Finds an item that is not on the page. */
  find: (id: string, signal: AbortSignal) => Promise<Named>;
  picture?: (item: Item) => ComponentChildren;
  name: (item: Item) => ComponentChildren;
  summary: (item: Item) => string;
  columns: readonly Column<Item>[];
  /** What happens after a deletion. */
  consequence: string;
  remove: (id: string) => Promise<void>;
}

/** The files or the albums of everyone, or of one account. An admin can only delete them. */
export function SiteList<Item extends SiteItem>({
  kind,
  scope,
  deleting,
  query,
  onQuery,
  load,
  find,
  consequence,
  remove,
  ...rows
}: SiteListOptions<Item>): VNode {
  const { search } = query;
  const { opened } = scope;
  const { go } = useRouter();
  const page = opened
    ? (`/admin/accounts/${opened.account.id}/${kind}` as const)
    : (`/admin/${kind}` as const);
  const { list, visible, heading, close, done } = useListPage({
    load,
    query,
    heading: opened?.heading,
    opened: deleting !== undefined || (!opened && scope.choosing),
    toPage: () => go(page, CLOSED),
  });
  const one = kind === "files" ? "file" : "album";
  const title = opened ? `${opened.account.username}'s ${kind}` : `Everyone's ${kind}`;
  return (
    <>
      {!opened && (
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
        >
          <Link to={`/admin/${kind}/account`} {...ABOVE} className={panelButton("other")}>
            Filter by account
          </Link>
        </PageHead>
      )}
      <ListView
        load={list}
        onPage={(next) => onQuery({ page: next, search })}
        empty={
          search
            ? `No ${one} has “${search}” in its name.`
            : `This ${opened ? "account" : "site"} has no ${one} yet.`
        }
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
                  <MenuLink to={`${page}/delete/${id}`} danger {...ABOVE}>
                    Delete
                  </MenuLink>
                </RowMenu>
              </>
            )}
          />
        )}
      </ListView>
      {!opened && scope.choosing && (
        <ChooseAccount kind={kind} accounts={scope.accounts} onClose={close} />
      )}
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
                opened?.onChange();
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

interface OwnerLinkProps extends Owner {
  /** What the page of the account opens on. */
  kind: "files" | "albums";
}

/** The account that has an item. It leads to its other ones. */
export function OwnerLink({ id, username, kind }: OwnerLinkProps): VNode {
  return (
    <Link to={`/admin/accounts/${id}/${kind}`} className="hover:text-accent-dark hover:underline">
      {username}
    </Link>
  );
}
