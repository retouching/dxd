export const SIDE = 3;
export const GAP = SIDE * SIDE - 1; // the piece that is missing, which is the last one

const MOVES = 80;

/** The piece at each place, from left to right and from top to bottom. */
export type Board = readonly number[];

export type Direction = "up" | "down" | "left" | "right";

export const SOLVED: Board = Array.from({ length: SIDE * SIDE }, (_, piece) => piece);

export function isSolved(board: Board): boolean {
  return board.every((piece, place) => piece === place);
}

export function placeOf(index: number): { row: number; column: number } {
  return { row: Math.floor(index / SIDE), column: index % SIDE };
}

function neighbors(place: number): number[] {
  const { row, column } = placeOf(place);
  return SOLVED.filter((other) => {
    const { row: otherRow, column: otherColumn } = placeOf(other);
    return Math.abs(otherRow - row) + Math.abs(otherColumn - column) === 1;
  });
}

export function canSlide(board: Board, piece: number): boolean {
  return neighbors(board.indexOf(GAP)).includes(board.indexOf(piece));
}

/** The board after a piece went into the gap, or the same one when the piece is not next to it. */
export function slide(board: Board, piece: number): Board {
  if (!canSlide(board, piece)) {
    return board;
  }
  return board.map((other) => {
    if (other === GAP) {
      return piece;
    }
    return other === piece ? GAP : other;
  });
}

/** Where a piece that moves in a direction comes from, seen from the gap. */
const ORIGINS: Readonly<Record<Direction, { row: number; column: number }>> = {
  up: { row: 1, column: 0 },
  down: { row: -1, column: 0 },
  left: { row: 0, column: 1 },
  right: { row: 0, column: -1 },
};

/** The piece that goes into the gap when it moves in a direction. */
export function pieceTo(board: Board, direction: Direction): number | undefined {
  const gap = placeOf(board.indexOf(GAP));
  const row = gap.row + ORIGINS[direction].row;
  const column = gap.column + ORIGINS[direction].column;
  return Math.min(row, column) >= 0 && Math.max(row, column) < SIDE
    ? board[row * SIDE + column]
    : undefined;
}

/** A board that can be solved, since only real moves led to it. */
export function shuffle(): Board {
  let board = SOLVED;
  let last: number | undefined;
  for (let move = 0; move < MOVES || isSolved(board); move++) {
    const pieces = neighbors(board.indexOf(GAP))
      .map((place) => board[place])
      .filter((candidate) => candidate !== undefined && candidate !== last);
    const piece = pieces[Math.floor(Math.random() * pieces.length)];
    if (piece === undefined) {
      continue;
    }
    board = slide(board, piece);
    last = piece;
  }
  return board;
}
