import type { ReactElement, ReactNode, Ref } from "react";
import { LeaningFigure } from "@/components/LeaningFigure";
import type { Mascot } from "@/mascots";

interface FigurePageProps {
  mascot: Mascot;
  title: string;
  /** To give the focus to the title. */
  heading?: Ref<HTMLHeadingElement>;
  /** Uses the width of the screen, for a list of pictures. */
  wide?: boolean;
  /** What comes below the panel. */
  footer?: ReactNode;
  /** The content of the panel, below its title. */
  children: ReactNode;
}

/** A mascot who leans on the top of one panel. */
export function FigurePage({
  mascot,
  title,
  heading,
  wide = false,
  footer,
  children,
}: FigurePageProps): ReactElement {
  return (
    <div data-mascot={mascot.key} className="art">
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <main
        className={`grid min-h-svh grid-cols-1 overflow-x-clip pt-4 pb-8 ${wide ? "content-start" : "content-center"}`}
      >
        <div
          className={`ml-[round(down,(100%-var(--panel))/2,1px)] w-(--panel) ${wide ? "[--panel:min(960px,100%-16px)]" : "[--panel:min(344px,100%-16px)] min-[480px]:[--panel:400px]"}`}
        >
          <LeaningFigure mascot={mascot} />
          <section
            aria-labelledby="panel-title"
            className="border-ink bg-paper border-2 p-5 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)] min-[480px]:px-6"
          >
            <h1
              ref={heading}
              id="panel-title"
              tabIndex={-1}
              className="pixel-16 font-bold wrap-anywhere outline-none"
            >
              {title}
            </h1>
            {children}
          </section>
          {footer && <div className="mt-8 grid justify-items-center">{footer}</div>}
        </div>
      </main>
    </div>
  );
}
