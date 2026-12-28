import type { ReactElement } from "react";
import { type Block, type Piece, readText } from "@/pages/text";

/** The text of a page, with its titles, its lists and its links. */
export function FormattedText({ text }: { text: string }): ReactElement {
  return (
    <div className="grid gap-3 text-pretty wrap-anywhere">
      {readText(text).map((block) => (
        <TextBlock key={block.lines[0].number} block={block} />
      ))}
    </div>
  );
}

function TextBlock({ block: { kind, lines } }: { block: Block }): ReactElement {
  switch (kind) {
    case "title":
      return (
        <h2 className="mt-2 font-bold">
          <Pieces pieces={lines[0].pieces} />
        </h2>
      );
    case "list":
      return (
        <ul className="grid list-[square] gap-1 pl-5">
          {lines.map(({ number, pieces }) => (
            <li key={number}>
              <Pieces pieces={pieces} />
            </li>
          ))}
        </ul>
      );
    case "paragraph":
      return (
        <p>
          {lines.map(({ number, pieces }) => (
            <span key={number} className="block">
              <Pieces pieces={pieces} />
            </span>
          ))}
        </p>
      );
  }
}

function Pieces({ pieces }: { pieces: readonly Piece[] }): readonly ReactElement[] {
  return pieces.map(({ start, text, href }) =>
    href === undefined ? (
      <span key={start}>{text}</span>
    ) : (
      <a
        key={start}
        href={href}
        rel="noreferrer"
        className="text-link hover:text-accent-dark underline"
      >
        {text}
      </a>
    ),
  );
}
