import rias from "@/assets/images/mascots/rias.png";

export interface Mascot {
  /** Its colors in styles.css have this name. */
  key: string;
  name: string;
  /** Written by art/pictures.py, with its ring but without the runes. */
  picture: string;
}

export const MASCOTS: readonly Mascot[] = [{ key: "rias", name: "Rias Gremory", picture: rias }];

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
