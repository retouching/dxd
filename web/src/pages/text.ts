import { formatSize } from "@/upload/format";

/** A part of a line: some text, or an address that becomes a link. */
export interface Piece {
  /** Its place in the line. */
  start: number;
  text: string;
  href?: string;
}

export interface Line {
  /** Its place in the text. */
  number: number;
  pieces: readonly Piece[];
}

/** Lines that go together. A title has one line, and the lines of a list are its items. */
export interface Block {
  kind: "title" | "paragraph" | "list";
  lines: readonly [Line, ...Line[]];
}

const ADDRESS = /https?:\/\/[^\s<>"]+|[\w.+-]+@[\w-]+(?:\.[\w-]+)+/g;

/** The signs that end a sentence after an address. */
const END = /[.,;:!?)\]]+$/;

function readPieces(line: string): readonly Piece[] {
  const pieces: Piece[] = [];
  let start = 0;
  for (const { 0: found, index } of line.matchAll(ADDRESS)) {
    const text = found.replace(END, "");
    const href = text.startsWith("http") ? text : `mailto:${text}`;
    pieces.push({ start, text: line.slice(start, index) }, { start: index, text, href });
    start = index + text.length;
  }
  return [...pieces, { start, text: line.slice(start) }].filter(({ text }) => text !== "");
}

const SIGNS = [
  ["title", /^#+\s+/],
  ["list", /^[-*]\s+/],
] as const;

/** Reads the text of a page. An empty line ends a paragraph or a list, "# " starts a title and "- " starts an item. */
export function readText(text: string): readonly Block[] {
  const blocks: Block[] = [];
  let open: Block["kind"] | undefined; // what the next line can go on with
  for (const [number, typed] of text.split("\n").entries()) {
    const line = typed.trim();
    if (line === "") {
      open = undefined;
      continue;
    }
    const [kind, sign] =
      SIGNS.find(([, start]) => start.test(line)) ?? (["paragraph", ""] as const);
    const read: Line = { number, pieces: readPieces(line.replace(sign, "")) };
    const last = blocks.at(-1);
    if (last && open === kind) {
      blocks.splice(-1, 1, { kind, lines: [...last.lines, read] });
    } else {
      blocks.push({ kind, lines: [read] });
    }
    open = kind === "title" ? undefined : kind;
  }
  return blocks;
}

/** The most bytes that the server keeps for a page. */
const MOST_BYTES = 100_000;

/** Finds what is wrong in a page before it is saved. */
export function checkText({ content, enabled }: { content: string; enabled: boolean }): {
  content?: string;
} {
  if (enabled && content.trim() === "") {
    return { content: "Write a text before the page goes online." };
  }
  const size = new TextEncoder().encode(content).length;
  return size > MOST_BYTES
    ? { content: `This text takes ${formatSize(size)}, and a page has 100 kB at most.` }
    : {};
}
