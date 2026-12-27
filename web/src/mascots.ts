import akeno from "@/assets/images/mascots/akeno.png";
import asia from "@/assets/images/mascots/asia.png";
import irina from "@/assets/images/mascots/irina.png";
import koneko from "@/assets/images/mascots/koneko.png";
import rias from "@/assets/images/mascots/rias.png";
import xenovia from "@/assets/images/mascots/xenovia.png";

export interface Mascot {
  /** Its colors in styles.css have this name. */
  key: string;
  name: string;
  /** Written by art/pictures.py, with its ring but without the runes. */
  picture: string;
}

export const MASCOTS: readonly Mascot[] = [
  { key: "rias", name: "Rias Gremory", picture: rias },
  { key: "akeno", name: "Akeno Himejima", picture: akeno },
  { key: "asia", name: "Asia Argento", picture: asia },
  { key: "koneko", name: "Koneko Toujou", picture: koneko },
  { key: "xenovia", name: "Xenovia Quarta", picture: xenovia },
  { key: "irina", name: "Irina Shidou", picture: irina },
];

/** The mascot with this key, or a random one. */
export function chooseMascot(key?: string): Mascot {
  const mascot =
    MASCOTS.find((candidate) => candidate.key === key) ??
    MASCOTS[Math.floor(Math.random() * MASCOTS.length)];
  if (!mascot) {
    throw new Error("the site has no mascot");
  }
  return mascot;
}
