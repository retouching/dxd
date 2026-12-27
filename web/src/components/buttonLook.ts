const COLORS = {
  main: "bg-accent text-on-accent hover:bg-accent-dark hover:text-paper",
  other:
    "bg-tile text-ink hover:bg-accent-light [--bevel-dark:var(--color-tile-dark)] [--bevel-light:var(--color-paper)]",
} as const;

/** What buttons, and links that look like one, share. The action that people most likely want is the main one. */
export function buttonLook(kind: keyof typeof COLORS): string {
  return `border-ink bevel border-2 font-bold ${COLORS[kind]}`;
}
