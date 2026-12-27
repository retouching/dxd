import { type KeyboardEvent, type ReactElement, useState } from "react";
import { HomeLink } from "@/components/lost/HomeLink";
import { OtherButton } from "@/components/lost/OtherButton";
import {
  type Board,
  type Direction,
  GAP,
  isSolved,
  pieceTo,
  placeOf,
  SIDE,
  SOLVED,
  shuffle,
  slide,
} from "@/components/lost/puzzle";
import type { SceneProps } from "@/components/lost/scenes";
import { Window } from "@/components/lost/Window";
import { type Mascot, nextMascot } from "@/mascots";

const PIECE = 52; // in pixels of the pictures

const KEYS: Readonly<Record<string, Direction>> = {
  ArrowUp: "up",
  ArrowDown: "down",
  ArrowLeft: "left",
  ArrowRight: "right",
};

/** A picture in pieces. One of them is missing, like the page. */
export function Puzzle({ mascot, onMascot, controls }: SceneProps): ReactElement {
  const [board, setBoard] = useState(shuffle);
  const [moves, setMoves] = useState(0);
  const solved = isSolved(board);

  function move(piece: number | undefined): void {
    const next = piece === undefined || solved ? board : slide(board, piece);
    if (next !== board) {
      setBoard(next);
      setMoves(moves + 1);
    }
  }

  function moveWithKey(event: KeyboardEvent): void {
    const direction = KEYS[event.key];
    if (direction) {
      event.preventDefault();
      move(pieceTo(board, direction));
    }
  }

  function startAgain(): void {
    setBoard(shuffle());
    setMoves(0);
    onMascot(nextMascot(mascot));
  }

  return (
    <Window {...controls} className="max-w-[352px] min-[640px]:max-w-[640px]">
      <div className="grid justify-items-center gap-4 p-4 min-[640px]:grid-cols-[auto_1fr] min-[640px]:justify-items-stretch min-[640px]:gap-5 min-[640px]:p-5">
        <div className="border-ink bg-accent-ink border-2">
          <div
            className="relative overflow-hidden"
            style={{
              width: `calc(${SIDE * PIECE} * var(--pixel))`,
              height: `calc(${SIDE * PIECE} * var(--pixel))`,
            }}
          >
            {SOLVED.filter((piece) => piece !== GAP || solved).map((piece) => (
              <Piece
                key={piece}
                mascot={mascot}
                piece={piece}
                board={board}
                solved={solved}
                onClick={() => move(piece)}
                onKeyDown={moveWithKey}
              />
            ))}
          </div>
        </div>
        <div className="flex flex-col gap-4">
          <p role="status" className="pixel-16">
            {solved
              ? `The picture is complete, in ${moves} moves. The page is still missing.`
              : "This picture has a missing piece too. Slide the others to put them back in order."}
          </p>
          {!solved && (
            <p className="hidden min-[640px]:block">
              Click a piece next to the gap, or use the arrow keys after a first click.
            </p>
          )}
          <div className="mt-auto grid gap-2">
            <HomeLink />
            <OtherButton label="Another picture" onClick={startAgain} />
          </div>
        </div>
      </div>
    </Window>
  );
}

interface PieceProps {
  mascot: Mascot;
  piece: number;
  board: Board;
  solved: boolean;
  onClick: () => void;
  onKeyDown: (event: KeyboardEvent) => void;
}

function Piece({ mascot, piece, board, solved, onClick, onKeyDown }: PieceProps): ReactElement {
  const { figure, sky } = mascot;
  const { row, column } = placeOf(board.indexOf(piece));
  const from = placeOf(piece);
  const [x, y] = figure.corner;
  const pixels = (value: number): string => `calc(${value} * var(--pixel))`;
  return (
    <button
      type="button"
      aria-label={`Piece ${piece + 1}, in row ${row + 1} and column ${column + 1}`}
      aria-disabled={solved}
      onClick={onClick}
      onKeyDown={onKeyDown}
      className={`absolute top-0 left-0 transition-transform duration-150 ease-[steps(4)] [image-rendering:pixelated] motion-reduce:transition-none ${solved ? "cursor-default" : "piece"}`}
      style={{
        width: pixels(PIECE),
        height: pixels(PIECE),
        transform: `translate(${column * 100}%, ${row * 100}%)`,
        backgroundImage: `url("${figure.picture}"), url("${sky}")`,
        backgroundRepeat: "no-repeat, repeat-x",
        backgroundSize: `${pixels(figure.width)} ${pixels(figure.height)}, ${pixels(4)} ${pixels(240)}`,
        backgroundPosition: `${pixels(-x - from.column * PIECE)} ${pixels(-y - from.row * PIECE)}, 0 ${pixels(-from.row * PIECE)}`,
      }}
    />
  );
}
