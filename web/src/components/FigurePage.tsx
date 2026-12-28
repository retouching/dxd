import type { ComponentChildren, Ref, VNode } from "preact";
import { buttonLook } from "@/components/buttonLook";
import { LeaningFigure } from "@/components/LeaningFigure";
import { SiteLink } from "@/components/SiteLink";
import type { Mascot } from "@/mascots";

const SIZES = {
  form: "[--panel:min(344px,100%-16px)] min-[480px]:[--panel:400px] min-[640px]:[--panel:480px]",
  text: "[--panel:min(680px,100%-16px)]",
  list: "[--panel:min(960px,100%-16px)]",
} as const;

interface FigurePageProps {
  mascot: Mascot;
  title: string;
  /** To give the focus to the title. */
  heading?: Ref<HTMLHeadingElement>;
  /** The width of the panel: a form, a text to read, or a list of pictures. */
  size?: keyof typeof SIZES;
  /** The last line of the panel, at its bottom. */
  foot?: ComponentChildren;
  /** What comes below the panel. */
  footer?: ComponentChildren;
  /** The content of the panel, below its title. */
  children: ComponentChildren;
}

/** A mascot who leans on the top of one panel, beside the name of the site. The top of a form stays in place when the form grows. The other panels reach the bottom of the window, so they have one size while they load and from page to page. The panel is in the middle of the window, scroll bar included, so this bar moves nothing when it comes. */
export function FigurePage({
  mascot,
  title,
  heading,
  size = "form",
  foot,
  footer,
  children,
}: FigurePageProps): VNode {
  const form = size === "form";
  return (
    <div data-mascot={mascot.key} className="[--pixel:1px] min-[640px]:[--pixel:2px]">
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <main
        className={`grid min-h-svh grid-cols-1 overflow-x-clip pt-4 pb-8 ${form ? "content-start" : ""}`}
      >
        <div
          className={`ml-[round(down,(100vw-var(--panel))/2,1px)] flex w-(--panel) flex-col ${SIZES[size]}`}
        >
          <div className={form ? "grid min-h-[calc(50svh-96px)] content-end" : ""}>
            <LeaningFigure mascot={mascot} named />
          </div>
          <section
            aria-labelledby="panel-title"
            className="border-ink bg-paper flex grow flex-col border-2 p-5 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)] min-[480px]:px-6"
          >
            <div className="flex items-start justify-between gap-4">
              <h1
                ref={heading ?? null}
                id="panel-title"
                tabIndex={-1}
                className="pixel-16 py-1 font-bold wrap-anywhere outline-none pointer-coarse:py-2"
              >
                {title}
              </h1>
              <SiteLink
                className={`${buttonLook("other")} grid min-h-8 shrink-0 place-items-center px-3 pointer-coarse:min-h-10`}
              >
                Home
              </SiteLink>
            </div>
            {children}
            {foot && (
              <div className="mt-auto pt-5">
                <div className="border-ink border-t-2 border-dotted pt-3">{foot}</div>
              </div>
            )}
          </section>
          {!form && (
            <div className="mt-8 grid min-h-10 grid-cols-1 justify-items-center pointer-coarse:min-h-12">
              {footer}
            </div>
          )}
        </div>
      </main>
    </div>
  );
}
