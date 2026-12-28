import type { RefObject } from "preact";
import { useCallback, useRef } from "preact/hooks";
import { usePanel } from "@/components/panel/panelContext";
import { useWindow } from "@/components/panel/window/useWindow";
import type { ListQuery, LoadList, Page } from "@/library/types";
import { type Load, useLoad } from "@/library/useLoad";

interface ListPageOptions<Item> {
  load: LoadList<Item>;
  query: ListQuery;
  /** The title of the page, when something else shows it. */
  heading?: RefObject<HTMLHeadingElement | null> | undefined;
  /** A window is above the list. */
  opened: boolean;
  /** Goes to the list, from a window that a link opened. */
  toPage: () => Promise<void>;
}

interface ListPage<Item> {
  list: Load<Page<Item>>;
  /** The items of the page, when they are here. */
  visible: readonly Item[] | undefined;
  /** For the title of the page. */
  heading: RefObject<HTMLHeadingElement | null>;
  /** Leaves the window without any change. */
  close: () => void;
  /** Leaves the window after a change, and says what it did. */
  done: (message: string) => void;
}

/** A page with a list and the windows above it. */
export function useListPage<Item>({
  load,
  query: { page, search },
  heading: given,
  opened,
  toPage,
}: ListPageOptions<Item>): ListPage<Item> {
  const { refresh, say } = usePanel();
  const list = useLoad(
    useCallback((signal) => load({ page, search }, signal), [load, page, search]),
  );
  const own = useRef<HTMLHeadingElement>(null);
  const heading = given ?? own;
  const { close, finish } = useWindow(opened, heading, toPage);
  return {
    list,
    visible: list.state.status === "ready" ? list.state.value.items : undefined,
    heading,
    close,
    done: (message) => {
      finish();
      list.reload();
      refresh();
      say(message);
    },
  };
}
