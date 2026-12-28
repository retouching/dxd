import { Link, useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import type { SiteAccess } from "@/admin/access";
import { describeEnd } from "@/admin/describe";
import { BlockAddress } from "@/components/panel/admin/access/BlockAddress";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { ListView } from "@/components/panel/ListView";
import { panelButton, ROW_BUTTON } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { SettingRows } from "@/components/panel/SettingRows";
import { useListPage } from "@/components/panel/useListPage";
import { ABOVE, type BLOCK_ACTIONS, type OpenWindow } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import type { ListQuery } from "@/library/types";

interface BlocksProps {
  access: SiteAccess;
  /** The window above the list. */
  opened: OpenWindow<keyof typeof BLOCK_ACTIONS> | undefined;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** The addresses that cannot upload without an account. */
export function Blocks({ access, opened, query, onQuery }: BlocksProps): ReactElement {
  const navigate = useNavigate();
  const { list, visible, heading, close, done } = useListPage({
    load: access.blocks,
    query,
    opened: opened !== undefined,
    toPage: () =>
      navigate({ to: "/admin/blocks", search: true, replace: true, resetScroll: false }),
  });
  return (
    <>
      <PageHead title="Blocked addresses" heading={heading}>
        <Link
          to="/admin/blocks/$action/{-$item}"
          params={{ action: "new" }}
          {...ABOVE}
          className={panelButton("main")}
        >
          Block an address
        </Link>
      </PageHead>
      <p className="mb-3 text-pretty">
        People at these addresses cannot upload without an account. Everything else works for them.
      </p>
      <ListView
        load={list}
        onPage={(page) => onQuery({ ...query, page })}
        empty="No address is blocked."
      >
        {(blocks) => (
          <SettingRows
            label="Blocked addresses"
            rows={blocks.map(({ id, range, until }) => ({
              id,
              title: range,
              text: `Blocked${describeEnd(until)}`,
              action: (
                <Link
                  to="/admin/blocks/$action/{-$item}"
                  params={{ action: "remove", item: id }}
                  {...ABOVE}
                  aria-label={`Unblock ${range}`}
                  className={ROW_BUTTON}
                >
                  Unblock
                </Link>
              ),
            }))}
          />
        )}
      </ListView>
      {opened?.action === "new" && (
        <BlockAddress
          block={async (range, duration) => {
            await access.block(range, duration);
            done(`${range} is blocked.`);
          }}
          onClose={close}
        />
      )}
      {opened?.action === "remove" && visible && (
        <Subject
          key={opened.item}
          item={visible.find(({ id }) => id === opened.item)}
          load={() => Promise.reject(new Error("This address is not on this page of the list."))}
          onClose={close}
        >
          {({ id, range }) => (
            <ConfirmDialog
              title={`Unblock ${range}?`}
              text="People there can upload files without an account again."
              button="Unblock"
              running="Unblocking…"
              action={async () => {
                await access.unblock(id);
                done(`${range} is not blocked any more.`);
              }}
              onClose={close}
            />
          )}
        </Subject>
      )}
    </>
  );
}
