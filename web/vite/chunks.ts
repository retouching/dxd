import { fileURLToPath } from "node:url";
import { normalizePath, type Rolldown } from "vite";

const path = (name: string): string => normalizePath(fileURLToPath(new URL(name, import.meta.url)));
const SITE = path("../src/main.tsx");
const PRIVATE = path("../src/private.tsx");
const REACT = /\/node_modules\/(?:react|react-dom|scheduler)\//;
const PANEL = /\/routes\/panel\//;

/** What needs a module. */
interface Use {
  readonly site: boolean; // the start of the site
  readonly privateFile: boolean; // the page of the private files
  readonly panel: number; // how many pages of the panel, which load after the start
  readonly outside: number; // how many of the other pages, which load after the start too
}

/** The scripts that hold the modules of several pages. A module goes to the first one that takes it. One that nothing takes stays with its only page. */
const SHARED: readonly { name: string; takes: (id: string, use: Use) => boolean }[] = [
  { name: "react", takes: (id) => REACT.test(id) }, // it changes less often than dxd, so browsers keep it for longer
  { name: "base", takes: (_, { site, privateFile }) => site && privateFile },
  { name: "site", takes: (_, { site }) => site },
  {
    name: "private-shared",
    takes: (_, { privateFile, panel, outside }) => privateFile && panel + outside > 0,
  },
  { name: "common", takes: (_, { panel, outside }) => panel > 0 && outside > 0 },
  { name: "pages", takes: (_, { outside }) => outside > 1 },
  { name: "panel", takes: (_, { panel }) => panel > 1 },
];

/** Returns the modules that run before this one, and this one. */
function needs(start: string, context: Rolldown.ChunkingContext): ReadonlySet<string> {
  const found = new Set([start]);
  for (const id of found) {
    for (const next of context.getModuleInfo(id)?.importedIds ?? []) {
      found.add(next);
    }
  }
  return found;
}

function readUses(context: Rolldown.ChunkingContext): (id: string) => Use {
  const site = needs(SITE, context);
  const privateFile = needs(PRIVATE, context);
  const later = new Set(
    [...site].flatMap((id) => context.getModuleInfo(id)?.dynamicallyImportedIds ?? []),
  );
  const pages = [...later].map((id) => ({ panel: PANEL.test(id), modules: needs(id, context) }));
  const count = (id: string, panel: boolean): number =>
    pages.filter((page) => page.panel === panel && page.modules.has(id)).length;
  return (id) => ({
    site: site.has(id),
    privateFile: privateFile.has(id),
    panel: count(id, true),
    outside: count(id, false),
  });
}

/** Puts together the modules that the same pages use, so a page loads a few scripts and not one per component. */
export function chunks(): Rolldown.CodeSplittingGroup[] {
  let read: ReturnType<typeof readUses> | undefined;
  return SHARED.map(({ name, takes }, index) => ({
    debugName: name,
    name: (id, context) => {
      read ??= readUses(context);
      return takes(id, read(id)) ? name : null;
    },
    priority: SHARED.length - index,
  }));
}
