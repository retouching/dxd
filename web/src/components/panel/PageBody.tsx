import type { ComponentChildren, VNode } from "preact";
import { useRef } from "preact/hooks";
import { useScrollKeys } from "@/components/panel/useScrollKeys";

/** The part of a page that scrolls on a large screen, down to the footer or to the frame. A small screen scrolls the whole page. It starts with a space, so its first row needs no line above it. */
export function PageBody({ children }: { children: ComponentChildren }): VNode {
  const area = useRef<HTMLDivElement>(null);
  useScrollKeys(area);
  return (
    <div
      ref={area}
      data-scroll
      className="tall:scroller tall:[scrollbar-gutter:stable] tall:overscroll-contain tall:pointer-fine:pr-2 relative -mx-3.5 grow px-3.5 pt-3.5 not-[:has(+footer)]:-mb-3.5 not-[:has(+footer)]:pb-3.5 min-[720px]:-mx-5 min-[720px]:px-5 min-[720px]:not-[:has(+footer)]:-mb-5 min-[720px]:not-[:has(+footer)]:pb-5 min-[960px]:min-h-0"
    >
      {children}
    </div>
  );
}
