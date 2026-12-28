/** One of the tabs above a page, a menu or a block of code. The one that is open has the color of what is below, and joins it over its line. */
export function tabLook(open: boolean, below: "bg-paper" | "bg-white" = "bg-paper"): string {
  const look = open ? `${below} marked -mb-0.5 font-bold` : "bg-tile hover:bg-tile-dark";
  return `border-ink flex min-h-8 items-center justify-center gap-2 border-2 border-b-0 px-3 focus-visible:z-1 pointer-coarse:min-h-10 ${look}`;
}
