// A QR code of ISO/IEC 18004, with what the address of an authenticator app needs: bytes, and the error correction M.

/** For each version from 1: codewords of correction in each block, then the number of blocks and their data codewords. */
const BLOCKS: readonly (readonly [
  ecc: number,
  ...groups: (readonly [count: number, data: number])[],
])[] = [
  [10, [1, 16]],
  [16, [1, 28]],
  [26, [1, 44]],
  [18, [2, 32]],
  [24, [2, 43]],
  [16, [4, 27]],
  [18, [4, 31]],
  [22, [2, 38], [2, 39]],
  [22, [3, 36], [2, 37]],
  [26, [4, 43], [1, 44]],
  [30, [1, 50], [4, 51]],
  [22, [6, 36], [2, 37]],
  [22, [8, 37], [1, 38]],
];

/** The centers of the small squares of each version. */
const CENTERS: readonly (readonly number[])[] = [
  [],
  [6, 18],
  [6, 22],
  [6, 26],
  [6, 30],
  [6, 34],
  [6, 22, 38],
  [6, 24, 42],
  [6, 26, 46],
  [6, 28, 50],
  [6, 30, 54],
  [6, 32, 58],
  [6, 34, 62],
];

const MASKS: readonly ((x: number, y: number) => boolean)[] = [
  (x, y) => (x + y) % 2 === 0,
  (_, y) => y % 2 === 0,
  (x) => x % 3 === 0,
  (x, y) => (x + y) % 3 === 0,
  (x, y) => (Math.floor(x / 3) + Math.floor(y / 2)) % 2 === 0,
  (x, y) => ((x * y) % 2) + ((x * y) % 3) === 0,
  (x, y) => (((x * y) % 2) + ((x * y) % 3)) % 2 === 0,
  (x, y) => (((x + y) % 2) + ((x * y) % 3)) % 2 === 0,
];

/** Multiplies two numbers of the field of 256 elements that the correction uses. */
function multiply(a: number, b: number): number {
  let product = 0;
  for (let bit = 7; bit >= 0; bit--) {
    product = (product << 1) ^ ((product >> 7) * 0x11d);
    product ^= ((b >> bit) & 1) * a;
  }
  return product;
}

/** The codewords that let a reader correct a block. */
function correct(data: readonly number[], count: number): readonly number[] {
  let divisor: readonly number[] = [1];
  let root = 1;
  for (let index = 0; index < count; index++) {
    const factor = root;
    divisor = [...divisor, 0].map(
      (value, place) => value ^ multiply(place > 0 ? (divisor[place - 1] ?? 0) : 0, factor),
    );
    root = multiply(root, 2);
  }
  const rest = [...data, ...Array.from({ length: count }, () => 0)];
  for (let index = 0; index < data.length; index++) {
    const lead = rest[index] ?? 0;
    for (const [place, factor] of divisor.entries()) {
      rest[index + place] = (rest[index + place] ?? 0) ^ multiply(factor, lead);
    }
  }
  return rest.slice(data.length);
}

/** Takes one codeword of each block in turn. */
function interleave(blocks: readonly (readonly number[])[]): readonly number[] {
  const longest = Math.max(...blocks.map((block) => block.length));
  return Array.from({ length: longest }, (_, place) =>
    blocks.flatMap((block) => block[place] ?? []),
  ).flat();
}

interface Codewords {
  version: number;
  words: readonly number[];
}

function encode(bytes: readonly number[]): Codewords {
  for (const [index, [ecc, ...groups]] of BLOCKS.entries()) {
    const version = index + 1;
    const lengthBits = version < 10 ? 8 : 16;
    const sizes = groups.flatMap(([count, data]) => Array.from({ length: count }, () => data));
    const capacity = sizes.reduce((sum, size) => sum + size, 0);
    if (4 + lengthBits + 8 * bytes.length <= 8 * capacity) {
      const bits = [
        "0100", // the mode of the bytes
        bytes.length.toString(2).padStart(lengthBits, "0"),
        ...bytes.map((byte) => byte.toString(2).padStart(8, "0")),
        "0000",
      ].join("");
      const data = (bits.slice(0, 8 * capacity).match(/.{1,8}/g) ?? []).map((byte) =>
        Number.parseInt(byte.padEnd(8, "0"), 2),
      );
      for (let fill = 0xec; data.length < capacity; fill ^= 0xec ^ 0x11) {
        data.push(fill);
      }
      let start = 0;
      const blocks = sizes.map((size) => {
        start += size;
        return data.slice(start - size, start);
      });
      const words = [
        ...interleave(blocks),
        ...interleave(blocks.map((block) => correct(block, ecc))),
      ];
      return { version, words };
    }
  }
  throw new Error("this text is too long for the QR code");
}

/** Adds the bits that protect a number, as the remainder of a division. */
function protect(value: number, divisor: number, bits: number): number {
  let rest = value << bits;
  for (let bit = 31 - Math.clz32(rest); bit >= bits; bit = 31 - Math.clz32(rest)) {
    rest ^= divisor << (bit - bits);
  }
  return (value << bits) | rest;
}

/** A square of modules. `undefined` is a module that has no value yet. */
type Grid = (boolean | undefined)[][];

function bitOf(value: number, bit: number): boolean {
  return ((value >> bit) & 1) === 1;
}

type Draw = (x: number, y: number, dark: boolean) => void;

const LARGE_MARK = [true, true, false, true, false]; // from the middle to the edge
const SMALL_MARK = [true, false, true];

function range(length: number): readonly number[] {
  return Array.from({ length }, (_, index) => index);
}

/** Everything but the codewords: the marks that a reader looks for, the mask and the version. */
function drawMarks(version: number, mask: number): Grid {
  const size = 17 + 4 * version;
  const grid: Grid = range(size).map(() => range(size).map(() => undefined));
  const draw: Draw = (x, y, dark) => {
    const row = grid[y];
    if (row && x >= 0 && x < size) {
      row[x] = dark;
    }
  };
  for (const index of range(size)) {
    draw(6, index, index % 2 === 0);
    draw(index, 6, index % 2 === 0);
  }
  const centers = CENTERS[version - 1] ?? [];
  const last = size - 7;
  const corners = ["6 6", `6 ${last}`, `${last} 6`]; // a large mark is there
  for (const x of centers) {
    for (const y of centers.filter((place) => !corners.includes(`${x} ${place}`))) {
      drawSquare(draw, x, y, SMALL_MARK);
    }
  }
  drawSquare(draw, 3, 3, LARGE_MARK);
  drawSquare(draw, size - 4, 3, LARGE_MARK);
  drawSquare(draw, 3, size - 4, LARGE_MARK);
  drawFormat(draw, size, mask);
  if (version >= 7) {
    drawVersion(draw, size, version);
  }
  return grid;
}

/** Draws the rings of a square around its middle. */
function drawSquare(draw: Draw, x: number, y: number, rings: readonly boolean[]): void {
  const width = 2 * rings.length - 1;
  for (const row of range(width)) {
    for (const column of range(width)) {
      const [dx, dy] = [column - rings.length + 1, row - rings.length + 1];
      draw(x + dx, y + dy, rings[Math.max(Math.abs(dx), Math.abs(dy))] === true);
    }
  }
}

/** Writes the mask and the level of the correction, twice. */
function drawFormat(draw: Draw, size: number, mask: number): void {
  const format = protect(mask, 0x537, 10) ^ 0x5412; // the bits of the correction M are 00
  const down = [0, 1, 2, 3, 4, 5, 7, 8, ...range(7).map((place) => size - 7 + place)];
  const left = [...range(8).map((place) => size - 1 - place), 7, 5, 4, 3, 2, 1, 0];
  for (const [bit, y] of down.entries()) {
    draw(8, y, bitOf(format, bit));
  }
  for (const [bit, x] of left.entries()) {
    draw(x, 8, bitOf(format, bit));
  }
  draw(8, size - 8, true);
}

/** Writes the version, twice. */
function drawVersion(draw: Draw, size: number, version: number): void {
  const bits = protect(version, 0x1f25, 12);
  for (const bit of range(18)) {
    const [long, short] = [size - 11 + (bit % 3), Math.floor(bit / 3)];
    draw(long, short, bitOf(bits, bit));
    draw(short, long, bitOf(bits, bit));
  }
}

/** All the modules in the order of the codewords: columns of two from the right, up then down. */
function pathOf(size: number): readonly (readonly [x: number, y: number])[] {
  return range((size - 1) / 2).flatMap((pair) => {
    const place = size - 1 - 2 * pair;
    const right = place > 6 ? place : place - 1; // the dotted column is not in a pair
    return range(size).flatMap((step) => {
      const y = pair % 2 === 0 ? size - 1 - step : step;
      return [[right, y] as const, [right - 1, y] as const];
    });
  });
}

/** Puts the codewords in the free modules. */
function fillWords(grid: Grid, words: readonly number[], mask: number): readonly boolean[][] {
  const inverts = MASKS[mask] ?? (() => false);
  const free = pathOf(grid.length).filter(([x, y]) => grid[y]?.[x] === undefined);
  for (const [index, [x, y]] of free.entries()) {
    const row = grid[y] ?? [];
    row[x] = bitOf(words[index >> 3] ?? 0, 7 - (index & 7)) !== inverts(x, y);
  }
  return grid.map((row) => row.map((dark) => dark === true));
}

type Code = readonly (readonly boolean[])[];

/** How hard a code is to read, with the rules of the standard. */
function penaltyOf(code: Code): number {
  const columns = code.map((_, x) => code.map((row) => row[x] === true));
  const lines = [...code, ...columns].map(linePenalty).reduce((sum, value) => sum + value, 0);
  const share = code.flat().filter(Boolean).length / code.length ** 2;
  return lines + 3 * countBlocks(code) + 10 * Math.floor(Math.abs(20 * share - 10));
}

/** Counts the long runs of one color and what looks like a large mark. */
function linePenalty(line: readonly boolean[]): number {
  const text = line.map((dark) => (dark ? "1" : "0")).join("");
  const runs = (text.match(/0{5,}|1{5,}/g) ?? []).reduce((sum, run) => sum + run.length - 2, 0);
  const marks = text.match(/(?=10111010000|00001011101)/g) ?? [];
  return runs + 40 * marks.length;
}

/** The squares of 2 modules by 2 that have one color. */
function countBlocks(code: Code): number {
  return code
    .slice(1)
    .flatMap((row, above) =>
      row
        .slice(1)
        .filter(
          (dark, before) =>
            row[before] === dark &&
            code[above]?.[before] === dark &&
            code[above]?.[before + 1] === dark,
        ),
    ).length;
}

/** The rows of the QR code of a text. A dark module is `true`. */
export function qrCode(text: string): Code {
  const { version, words } = encode([...new TextEncoder().encode(text)]);
  const codes = MASKS.map((_, mask) => fillWords(drawMarks(version, mask), words, mask));
  const penalties = codes.map(penaltyOf);
  return codes[penalties.indexOf(Math.min(...penalties))] ?? [];
}
