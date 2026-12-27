import type { ReactElement, ReactNode, Ref } from "react";
import { LeaningFigure } from "@/components/LeaningFigure";
import type { Mascot } from "@/mascots";

interface FigurePageProps {
  mascot: Mascot;
  title: string;
  /** To give the focus to the title. */
  heading?: Ref<HTMLHeadingElement>;
  /** The content of the panel, below its title. */
  children: ReactNode;
}

/** A mascot who leans on the top of one panel. */
export function FigurePage({ mascot, title, heading, children }: FigurePageProps): ReactElement {
  return (
    <div data-mascot={mascot.key} className="art">
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <main className="grid min-h-svh grid-cols-1 content-center overflow-x-clip pt-4 pb-8">
        <div className="ml-[round(down,(100%-var(--panel))/2,1px)] w-(--panel) [--panel:min(344px,100%-16px)] min-[480px]:[--panel:400px]">
          <LeaningFigure mascot={mascot} />
          <section
            aria-labelledby="panel-title"
            className="border-ink bg-paper border-2 p-5 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)] min-[480px]:px-6"
          >
            <h1
              ref={heading}
              id="panel-title"
              tabIndex={-1}
              className="pixel-16 font-bold outline-none"
            >
              {title}
            </h1>
            {children}
          </section>
        </div>
      </main>
    </div>
  );
}
