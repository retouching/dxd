import { buttonLook } from "@/components/buttonLook";

/** The buttons of the panel all have this height. */
const HEIGHT = "min-h-8 pointer-coarse:min-h-10";

const OFF =
  "disabled:border-ink/40 disabled:text-ink/60 disabled:cursor-default disabled:bg-paper disabled:shadow-none forced-colors:disabled:text-[GrayText]";

/** A button, or a link that looks like one. A page has one main action at most. */
export function panelButton(kind: Parameters<typeof buttonLook>[0]): string {
  return `${buttonLook(kind)} ${HEIGHT} ${OFF} grid shrink-0 place-items-center px-3 whitespace-nowrap`;
}

/** A button with an icon in the place of its text. */
export const SQUARE = `${buttonLook("other")} ${OFF} grid size-8 shrink-0 place-items-center pointer-coarse:size-10`;

export const SEARCH = `field pixel-14 h-8 w-full px-2 pointer-coarse:h-10`;

/** The buttons at the end of the rows of settings have the same width, so they make a column. */
export const ROW_BUTTON = `${panelButton("other")} min-w-23`;

/** A second action in a window, which looks like a link and asks a question first. */
export const QUESTION = "text-link hover:text-accent-dark underline pointer-coarse:min-h-10";

/** One line of a list in a window, for a list where the choice of a line does the action. */
export const CHOICE =
  "hover:bg-tile focus-visible:bg-tile flex w-full items-center justify-between gap-3 px-2 py-2 text-left focus-visible:shadow-none focus-visible:-outline-offset-2 pointer-coarse:min-h-10";

/** One of the links that share the top of a page or of the menu. The one that is open joins what is below the line. */
export function tab(open: boolean): string {
  const look = open ? "bg-paper marked -mb-0.5 font-bold" : "bg-tile hover:bg-tile-dark";
  return `border-ink flex min-h-8 items-center justify-center gap-2 border-2 border-b-0 px-3 focus-visible:z-1 pointer-coarse:min-h-10 ${look}`;
}
