import type { ComponentChildren, Ref, VNode } from "preact";

interface PageHeadProps {
  title: ComponentChildren;
  /** To give the focus to the title, when what had it is gone. */
  heading?: Ref<HTMLHeadingElement>;
  /** A `BackLink`, at the left of the title. */
  back?: ComponentChildren;
  /** Square buttons. On a phone, the main action goes below them. */
  tools?: ComponentChildren;
  /** The search, which has its own line on a phone. */
  search?: ComponentChildren;
  /** Takes the place of the search on a large screen. */
  bar?: ComponentChildren;
  /** What the page is about, below the title. */
  note?: ComponentChildren;
  /** Links with the `tab` look of look.ts. They stand on the line that ends the head. */
  tabs?: ComponentChildren;
  /** The buttons. The main action is the last one. */
  children?: ComponentChildren;
}

/** The top of every page of the panel. A line separates it from the page, like the `PageFoot`, and covers the dotted one of a first row. */
export function PageHead({
  title,
  heading,
  back,
  tools,
  search,
  bar,
  note,
  tabs,
  children,
}: PageHeadProps): VNode {
  return (
    <header
      className={`border-ink bg-tile/30 relative z-2 -mx-3.5 -mt-3.5 -mb-0.5 shrink-0 border-b-2 px-3.5 pt-3 min-[720px]:-mx-5 min-[720px]:-mt-5 min-[720px]:px-5 ${tabs ? "" : "pb-3"}`}
    >
      <div className="flex min-h-8 flex-wrap items-center gap-2 pointer-coarse:min-h-10">
        {back}
        <h1
          ref={heading ?? null}
          tabIndex={-1}
          className={`pixel-16 mr-auto min-w-0 font-bold wrap-anywhere outline-none ${back !== undefined ? "flex-1" : ""}`}
        >
          {title}
        </h1>
        {tools && <div className="flex gap-1.5">{tools}</div>}
        {bar}
        {search && (
          <div
            className={`max-[719px]:order-2 max-[719px]:w-full min-[720px]:w-70 ${bar ? "min-[720px]:hidden" : ""}`}
          >
            {search}
          </div>
        )}
        {children && (
          <div
            className={`flex gap-2 ${tools !== undefined ? "max-[719px]:order-2 max-[719px]:basis-full max-[719px]:*:grow" : ""}`}
          >
            {children}
          </div>
        )}
        {note && <div className="order-1 w-full py-1 text-pretty">{note}</div>}
      </div>
      {tabs && <div className="mt-2">{tabs}</div>}
    </header>
  );
}
