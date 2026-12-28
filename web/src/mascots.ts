import akenoFigure from "@/assets/images/figures/akeno.webp";
import asiaFigure from "@/assets/images/figures/asia.webp";
import irinaFigure from "@/assets/images/figures/irina.webp";
import konekoFigure from "@/assets/images/figures/koneko.webp";
import riasFigure from "@/assets/images/figures/rias.webp";
import xenoviaFigure from "@/assets/images/figures/xenovia.webp";
import akeno from "@/assets/images/mascots/akeno.webp";
import asia from "@/assets/images/mascots/asia.webp";
import irina from "@/assets/images/mascots/irina.webp";
import koneko from "@/assets/images/mascots/koneko.webp";
import rias from "@/assets/images/mascots/rias.webp";
import xenovia from "@/assets/images/mascots/xenovia.webp";
import akenoSky from "@/assets/images/skies/akeno.webp";
import asiaSky from "@/assets/images/skies/asia.webp";
import irinaSky from "@/assets/images/skies/irina.webp";
import konekoSky from "@/assets/images/skies/koneko.webp";
import riasSky from "@/assets/images/skies/rias.webp";
import xenoviaSky from "@/assets/images/skies/xenovia.webp";

export type MascotKey = "rias" | "akeno" | "asia" | "koneko" | "xenovia" | "irina";

export interface Figure {
  picture: string;
  width: number;
  height: number;
  /** The corner of the square around the face, where the puzzle is cut. */
  corner: readonly [x: number, y: number];
  /** The column that comes in the middle of a panel, when the figure leans on it. */
  middle: number;
  /** The first column that touches the panel. */
  left: number;
  /** Where the name of the site starts, beside the figure: a column, and a number of rows above the edge of the panel. */
  beside: readonly [column: number, row: number];
  /** How many rows, from the last one, are below the edge of this panel. */
  sink: number;
  /** Whether these rows are in front of the panel instead of behind it. */
  over?: true;
}

// scripts/pictures.py writes the pictures.
export interface Mascot {
  /** Its colors in styles.css have this name. */
  key: MascotKey;
  name: string;
  /** The medallion, with its ring but without the runes. */
  picture: string;
  /** The whole drawing, without a background. */
  figure: Figure;
  /** A strip that repeats from left to right. */
  sky: string;
}

export const MASCOTS: readonly Mascot[] = [
  {
    key: "rias",
    name: "Rias Gremory",
    picture: rias,
    figure: {
      picture: riasFigure,
      width: 251,
      height: 183,
      corner: [4, 14],
      middle: 126,
      left: 20,
      beside: [200, 3],
      sink: 8,
      over: true,
    },
    sky: riasSky,
  },
  {
    key: "akeno",
    name: "Akeno Himejima",
    picture: akeno,
    figure: {
      picture: akenoFigure,
      width: 213,
      height: 200,
      corner: [57, 4],
      middle: 120,
      left: 45,
      beside: [209, 3],
      sink: 34,
    },
    sky: akenoSky,
  },
  {
    key: "asia",
    name: "Asia Argento",
    picture: asia,
    figure: {
      picture: asiaFigure,
      width: 158,
      height: 200,
      corner: [1, 0],
      middle: 80,
      left: 27,
      beside: [143, 3],
      sink: 44,
    },
    sky: asiaSky,
  },
  {
    key: "koneko",
    name: "Koneko Toujou",
    picture: koneko,
    figure: {
      picture: konekoFigure,
      width: 138,
      height: 162,
      corner: [-9, 6],
      middle: 70,
      left: 20,
      beside: [138, 3],
      sink: 20,
    },
    sky: konekoSky,
  },
  {
    key: "xenovia",
    name: "Xenovia Quarta",
    picture: xenovia,
    figure: {
      picture: xenoviaFigure,
      width: 150,
      height: 131,
      corner: [-1, -25],
      middle: 76,
      left: 14,
      beside: [134, 3],
      sink: 14,
    },
    sky: xenoviaSky,
  },
  {
    key: "irina",
    name: "Irina Shidou",
    picture: irina,
    figure: {
      picture: irinaFigure,
      width: 232,
      height: 123,
      corner: [5, -33],
      middle: 96,
      left: 14,
      beside: [162, 22],
      sink: 20,
    },
    sky: irinaSky,
  },
];

let last: Mascot | undefined;

/** The mascot with this key, or the one of the last page. The first page of a visit has a random one. */
export function chooseMascot(key?: string): Mascot {
  last =
    MASCOTS.find((candidate) => candidate.key === key) ??
    last ??
    MASCOTS[Math.floor(Math.random() * MASCOTS.length)];
  if (!last) {
    throw new Error("the site has no mascot");
  }
  return last;
}

export function nextMascot({ key }: Mascot): Mascot {
  const index = MASCOTS.findIndex((mascot) => mascot.key === key);
  return MASCOTS[(index + 1) % MASCOTS.length] ?? chooseMascot();
}
