import type { MascotKey } from "@/mascots";

/** What each mascot says about a page that does not exist. */
export const LINES: Readonly<Record<MascotKey, readonly string[]>> = {
  rias: [
    "My whole family searched for this page. I am sorry, it is not here.",
    "I asked this page to join my family. It does not exist, so it could not answer.",
    "As expected of you, to find the one address with nothing behind it.",
    "You did check the address first, right? ...I see. Let us go back together.",
    "Losing one page does not lose the game. Now, let us go home.",
    "As president of the Occult Research Club, I can tell you nobody ever summoned this page.",
  ],
  akeno: [
    "Oh, my. You came all this way for a page that is not here?",
    "My, my. But isn't looking for it more thrilling than finding it?",
    "Oh, my. Such a troubled face. May I look at it a little longer?",
    "If the page is hiding from you, shall I punish it with a little lightning?",
    "The President told me to help you. She did not say how fast.",
    "I will keep this mistake a secret from the President. You owe me one.",
  ],
  asia: [
    "Let me say a prayer for your page... Ow! I forgot that I am a devil now!",
    "Oh, Lord, forgive me! I looked everywhere, and I could not find this page!",
    "My Sacred Gear heals wounds, but it does nothing for a broken link.",
    "I-I am sure you will find the right address if you do your best!",
    "We can look for it together! ...But maybe from the home page?",
    "I get lost all the time too, so please do not feel bad!",
  ],
  koneko: [
    "...Nothing here.",
    "You typed it wrong. ...Pathetic.",
    "Sage arts cannot heal a broken link. I tried.",
    "Fried Chicken lost it. Probably.",
    "I will look again for sweets. Only for sweets.",
    "...Are you going to stand there all day? Home is that way.",
  ],
  xenovia: [
    "There is no page here? All right. Let's make one.",
    "I swung Ex-Durandal at this address. Now there is even less here.",
    "The Church sent me a new sword, but no page. I can only offer the sword.",
    "Kiryuu said that a 404 makes the best memories. I do not see why yet.",
    "I do not see the problem. You asked for nothing, and you got it.",
    "Next time, check the address twice. Then strike.",
  ],
  irina: [
    "I am Lord Michael's ace! ...And even I could not find this page.",
    "An angel has a heart big enough to forgive a typo!",
    "If I say that the page exists, will I fall? ...There is no page! No page!",
    "I asked Heaven for your page. They told me to check the address. Amen!",
    "I still have faith in this page! ...It is not coming, is it?",
    "Peace comes first! So let us not fight over one missing page.",
  ],
};

/** A random line of a mascot, other than the previous one. */
export function pickLine(key: MascotKey, previous?: string): string {
  const others = LINES[key].filter((line) => line !== previous);
  return others[Math.floor(Math.random() * others.length)] ?? "";
}
