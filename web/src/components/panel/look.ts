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
