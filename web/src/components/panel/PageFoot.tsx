import type { ComponentChildren, VNode } from "preact";

/** The last line of a page. It stays visible while the rest scrolls. */
export function PageFoot({ children }: { children: ComponentChildren }): VNode {
  return (
    <footer className="border-ink bg-paper sticky bottom-0 z-1 -mx-3.5 -mb-3.5 border-t-2 px-3.5 py-2 min-[720px]:-mx-5 min-[720px]:-mb-5 min-[720px]:px-5">
      {children}
    </footer>
  );
}
