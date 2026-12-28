import type { ReactElement, ReactNode } from "react";
import { LeaningFigure } from "@/components/LeaningFigure";
import type { Mascot } from "@/mascots";

interface PanelFrameProps {
  mascot: Mascot;
  /** What comes under the mascot. */
  menu: ReactNode;
  children: ReactNode;
}

const BOX =
  "border-ink bg-paper border-2 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)]";

/** The menu on the left with its mascot, and one page on the right. Narrow screens have the menu above the page. Both reach the bottom of the screen, even when the page is short. */
export function PanelFrame({ mascot, menu, children }: PanelFrameProps): ReactElement {
  return (
    <div data-mascot={mascot.key}>
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <div className="mx-auto grid min-h-svh max-w-[1240px] grid-cols-1 grid-rows-[auto_1fr] gap-5 overflow-x-clip px-2 pt-2 pb-5 min-[960px]:grid-cols-[232px_minmax(0,1fr)] min-[960px]:grid-rows-1 min-[960px]:gap-6 min-[960px]:p-6 min-[960px]:pb-9">
        <div className="top-6 self-start [--pixel:0.5px] max-[959px]:w-full min-[960px]:flex min-[960px]:min-h-[calc(100svh-60px)] min-[960px]:flex-col min-[960px]:[--pixel:1px] max-[959px]:[&_img]:[image-rendering:auto] [@media(min-width:960px)_and_(min-height:820px)]:sticky">
          <LeaningFigure mascot={mascot} />
          <div className={`${BOX} min-[960px]:flex min-[960px]:grow min-[960px]:flex-col`}>
            {menu}
          </div>
        </div>
        <main className={`${BOX} p-3.5 min-[720px]:p-5`}>{children}</main>
      </div>
    </div>
  );
}
