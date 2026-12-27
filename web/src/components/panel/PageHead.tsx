import type { ReactElement, ReactNode, Ref } from "react";

interface PageHeadProps {
  title: ReactNode;
  /** To give the focus to the title, when what had it is gone. */
  heading?: Ref<HTMLHeadingElement>;
  /** A link to the list, above the title. */
  back?: ReactNode;
  /** Square buttons, which go next to the link on a phone. */
  tools?: ReactNode;
  /** The search, which has its own line on a phone. */
  search?: ReactNode;
  /** Takes the place of the search on a large screen. */
  bar?: ReactNode;
  /** The buttons. The main action is the last one. */
  children?: ReactNode;
}

/** The first line of every page of the panel. */
export function PageHead({
  title,
  heading,
  back,
  tools,
  search,
  bar,
  children,
}: PageHeadProps): ReactElement {
  return (
    <header className="mb-2.5 flex min-h-8 flex-wrap items-center gap-2 pointer-coarse:min-h-10">
      {back && (
        <div className={tools ? "mr-auto min-[720px]:basis-full" : "basis-full"}>{back}</div>
      )}
      <h1
        ref={heading}
        tabIndex={-1}
        className={`pixel-16 mr-auto min-w-0 font-bold wrap-anywhere outline-none ${back !== undefined ? "grow max-[719px]:order-2 max-[719px]:basis-[55%]" : ""}`}
      >
        {title}
      </h1>
      {tools && <div className="flex gap-1.5 max-[719px]:order-1">{tools}</div>}
      {bar}
      {search && (
        <div
          className={`max-[719px]:order-last max-[719px]:w-full min-[720px]:w-70 ${bar ? "min-[720px]:hidden" : ""}`}
        >
          {search}
        </div>
      )}
      {children && <div className="flex gap-2 max-[719px]:order-3">{children}</div>}
    </header>
  );
}
