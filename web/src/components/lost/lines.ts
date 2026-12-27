import type { MascotKey } from "@/mascots";

/** What each mascot says about a page that does not exist. */
export const LINES: Readonly<Record<MascotKey, readonly string[]>> = {
  rias: [
    "There is no page here. As president of the Occult Research Club, I checked it myself.",
    "Even a devil cannot grant a wish made at an address that does not exist.",
    "You came all this way for a page that is not there? Come, I will take you home.",
    "A contract needs a valid address. This one has a mistake in it.",
    "Do not make that face. Losing one page is not checkmate.",
    "I would protect this page with my life. If only there were one.",
  ],
  akeno: [
    "Ara ara, are you lost? There is no page here.",
    "Ufufu. I struck this address with lightning, and still nothing came out.",
    "My, such a troubled face. I could watch it a little longer.",
    "The president asked me to look for this page. Shall we tell her it never existed?",
    "Would you like some tea before you go home? The page will not come anyway.",
    "Ara, you typed that address yourself? How naughty.",
  ],
  asia: [
    "I am so sorry! I looked everywhere, and I could not find this page.",
    "I can heal almost anything, but not an address.",
    "Dear Lord, please guide this lost visitor... Ow! My head!",
    "Um... is it possible that there is a typo? I make them all the time!",
    "Please do not be sad! The home page is very kind, I promise.",
    "I got lost on my way here too. Shall we go back together?",
  ],
  koneko: [
    "...No page here.",
    "...Typo.",
    "I sniffed around. Nothing. Not even a snack.",
    "Go home. Bring sweets next time.",
    "...You are staring. The page is still not here.",
    "I could punch the server. It would not help.",
  ],
  xenovia: [
    "I cut this address in two with Durandal. There was no page inside.",
    "So the page does not exist. Good. One less enemy.",
    "I do not see the problem. You asked for nothing, and you got it.",
    "In the Church, we were taught to never give up. In this case, give up.",
    "Should I hit it harder? That usually works.",
    "I read the address three times. I still do not understand it.",
  ],
  irina: [
    "Leave it to me, an angel! ...Sorry, there is no page here. Amen!",
    "I asked Heaven about this address. They do not have it either!",
    "A lost lamb! The home page is this way, amen!",
    "We are childhood friends, so I will be honest: this link is broken.",
    "I drew you a map to the page! ...It turns out I drew a horse.",
    "Do not lose faith! Lose the last part of the address instead.",
  ],
};

/** A random line of a mascot, other than the previous one. */
export function pickLine(key: MascotKey, previous?: string): string {
  const others = LINES[key].filter((line) => line !== previous);
  return others[Math.floor(Math.random() * others.length)] ?? "";
}
