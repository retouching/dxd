import { describe, expect, it } from "vitest";
import { canSlide, GAP, isSolved, pieceTo, SOLVED, shuffle, slide } from "@/components/lost/puzzle";

describe("the puzzle", () => {
  it("moves a piece into the gap next to it", () => {
    const board = slide(SOLVED, 7);
    expect(board).toEqual([0, 1, 2, 3, 4, 5, 6, GAP, 7]);
    expect(slide(board, 7)).toEqual(SOLVED);
  });

  it("leaves the other pieces where they are", () => {
    expect(canSlide(SOLVED, 4)).toBe(false);
    expect(slide(SOLVED, 4)).toBe(SOLVED);
    expect(slide(SOLVED, 6)).toBe(SOLVED); // at the other end of the row of the gap
  });

  it("finds the piece that an arrow key moves", () => {
    expect(pieceTo(SOLVED, "down")).toBe(5);
    expect(pieceTo(SOLVED, "right")).toBe(7);
    expect(pieceTo(SOLVED, "up")).toBeUndefined();
    expect(pieceTo(SOLVED, "left")).toBeUndefined();
    const board = [0, 1, 2, 3, GAP, 5, 6, 7, 4];
    expect(pieceTo(board, "up")).toBe(7);
    expect(pieceTo(board, "left")).toBe(5);
  });

  it("starts in disorder, with a solution", () => {
    for (let game = 0; game < 200; game++) {
      const board = shuffle();
      expect(isSolved(board)).toBe(false);
      expect([...board].sort()).toEqual(SOLVED);
      // Half of the orders have no solution. Without the gap, the others have an even number of inversions.
      const pieces = board.filter((piece) => piece !== GAP);
      const inversions = pieces.flatMap((piece, place) =>
        pieces.slice(place + 1).filter((later) => later < piece),
      );
      expect(inversions.length % 2).toBe(0);
    }
  });
});
