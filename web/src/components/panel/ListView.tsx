import type { ReactElement, ReactNode } from "react";
import { Loading } from "@/components/Loading";
import { panelButton } from "@/components/panel/look";
import { PageBody } from "@/components/panel/PageBody";
import { PageFoot } from "@/components/panel/PageFoot";
import { Pager } from "@/components/panel/Pager";
import { usePanel } from "@/components/panel/panelContext";
import type { Page } from "@/library/types";
import type { Load } from "@/library/useLoad";

interface ListViewProps<Item> {
  load: Load<Page<Item>>;
  onPage: (page: number) => void;
  /** What a list without any item says. */
  empty: string;
  children: (items: readonly Item[]) => ReactNode;
}

/** A page of a list, or why it is not visible. */
export function ListView<Item>({ load, ...list }: ListViewProps<Item>): ReactElement {
  return <Loaded load={load}>{(page) => <PageOf page={page} {...list} />}</Loaded>;
}

interface PageOfProps<Item> extends Omit<ListViewProps<Item>, "load"> {
  page: Page<Item>;
}

/** A page of a list that is already here. */
export function PageOf<Item>({ page, onPage, empty, children }: PageOfProps<Item>): ReactElement {
  if (page.items.length === 0) {
    return <NoItem page={page} empty={empty} onPage={onPage} />;
  }
  return (
    <>
      <PageBody key={page.number}>{children(page.items)}</PageBody>
      <PageFoot>
        <Pager page={page} onPage={onPage} />
      </PageFoot>
    </>
  );
}

interface NoItemProps {
  page: Page<unknown>;
  empty: string;
  onPage: (page: number) => void;
}

/** A page of a list without any item. The last page can be empty after a deletion. */
export function NoItem({ page: { total, size }, empty, onPage }: NoItemProps): ReactElement {
  if (total === 0) {
    return (
      <p className="border-ink grid grow place-content-center border-t-2 border-dotted py-6 text-center text-pretty">
        {empty}
      </p>
    );
  }
  return (
    <div className="border-ink grid grow place-content-center justify-items-center gap-3 border-t-2 border-dotted py-6">
      <p>This page is empty.</p>
      <button
        type="button"
        onClick={() => onPage(Math.ceil(total / size))}
        className={panelButton("other")}
      >
        Go to the last page
      </button>
    </div>
  );
}

interface LoadedProps<Value> {
  load: Load<Value>;
  children: (value: Value) => ReactNode;
}

/** What the server sent. It stays visible while the next answer comes. */
export function Loaded<Value>({
  load: { state, reload },
  children,
}: LoadedProps<Value>): ReactElement {
  const { refresh } = usePanel();
  if (state.status === "ready") {
    return (
      <div aria-busy={state.updating} className="flex min-h-0 grow flex-col">
        {children(state.value)}
      </div>
    );
  }
  return (
    <div className="border-ink grid min-h-40 grow place-content-center justify-items-center gap-3 border-t-2 border-dotted text-center">
      {state.status === "loading" ? (
        <Loading />
      ) : (
        <>
          <p role="alert" className="text-alert font-bold">
            {state.reason}
          </p>
          <button
            type="button"
            onClick={() => {
              reload();
              refresh(); // it finds out when the session is over
            }}
            className={panelButton("other")}
          >
            Try again
          </button>
        </>
      )}
    </div>
  );
}
