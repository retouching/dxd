import scene from "@/assets/images/ground.png";
import akeno from "@/assets/images/mascots/akeno.png";
import asia from "@/assets/images/mascots/asia.png";
import irina from "@/assets/images/mascots/irina.png";
import koneko from "@/assets/images/mascots/koneko.png";
import rias from "@/assets/images/mascots/rias.png";
import xenovia from "@/assets/images/mascots/xenovia.png";
import type { MockAccount } from "./accounts";
import { seconds } from "./answer";
import type { MockAlbum, MockFile } from "./library";

// What the account of "pnpm mock" has online.

const HOUR = 3600;
const DAY = 24 * HOUR;

type Line = readonly [
  name: string,
  size: number,
  category: NonNullable<MockFile["category"]>,
  options?: { days?: number; thumbnail?: string; password?: string },
];

const LINES: readonly Line[] = [
  ["club president.png", 1_248_903, "image", { thumbnail: rias, days: 7 }],
  ["school festival 2026.mp4", 184_320_771, "video", { thumbnail: irina, days: 30 }],
  ["ending theme (final mix).flac", 38_412_006, "audio", { password: "password" }],
  ["koneko eats all the cookies.png", 842_113, "image", { thumbnail: koneko }],
  ["sparring notes.pdf", 2_104_555, "document", { password: "password", days: 90 }],
  ["xenovia, new hair color.jpg", 1_901_442, "image", { thumbnail: xenovia }],
  ["queen of hearts.webp", 614_208, "image", { thumbnail: akeno, days: 30 }],
  ["Screenshot_20261225_184210_a_very_long_name_that_a_phone_gave_to_it.png", 3_402_118, "image"],
  ["old clubhouse save files.zip", 412_500_000, "other", { password: "password" }],
  ["asia, first day at school.jpg", 2_640_020, "image", { thumbnail: asia }],
  ["2026-12-24 karaoke.m4a", 12_911_000, "audio", { days: 365 }],
  ["irina bought more ribbons.jpg", 2_208_331, "image", { thumbnail: irina }],
  ["training camp, day 2.mov", 1_100_000_000, "video", { thumbnail: rias, days: 90 }],
  ["homework_v3_really_final.docx", 88_064, "document", { password: "password", days: 30 }],
  ["clubroom floor.png", 5_210_000, "image", { thumbnail: scene }],
];

const COPIES = 4; // enough for several pages

/** The most recent files come first. */
export function exampleFiles(owner: string): readonly MockFile[] {
  const now = seconds();
  return Array.from({ length: COPIES }, (_, copy) =>
    LINES.map(([name, size, category, { days, thumbnail, password } = {}], line) => {
      const number = copy * LINES.length + line;
      return {
        id: `example${String(number).padStart(3, "0")}`,
        name: copy === 0 ? name : name.replace(/(\.\w+)$/, ` (${copy})$1`),
        owner,
        size,
        category,
        uploaded_at: now - number * 5 * HOUR,
        expires_at: days === undefined ? null : now + days * DAY,
        ...(thumbnail !== undefined && { thumbnail }),
        ...(password !== undefined && { password }),
      };
    }),
  ).flat();
}

/** The other accounts of the site. */
export function exampleAccounts(): readonly MockAccount[] {
  const now = seconds();
  const limit = 50_000_000_000;
  const lines: readonly (readonly [
    username: string,
    used: number,
    days: number,
    state?: Partial<MockAccount>,
  ])[] = [
    ["irina", 5_540_200_118, 44],
    ["gasper", 49_902_113_507, 58, { blocked: { until: now + 7 * DAY } }],
    ["xenovia", 640_118_004, 120],
    ["raynare", 0, 266, { banned: { until: null } }],
    ["asia", 1_904_511_870, 261],
    ["Kiba_Yuuto", 9_312_004_551, 294],
    ["koneko", 22_704_980_016, 294, { storage_limit: 100_000_000_000 }],
  ];
  return lines.map(([username, elsewhere, days, state]) => ({
    username,
    password: "password",
    elsewhere,
    storage_limit: limit,
    created_at: now - days * DAY,
    ...state,
  }));
}

export function exampleAlbums(owner: string): readonly MockAlbum[] {
  const files = (...numbers: readonly number[]): readonly string[] =>
    numbers.map((number) => `example${String(number).padStart(3, "0")}`);
  return [
    { id: "p7w3n8rt5c", name: "Occult Research Club", owner, files: files(0, 3, 9, 5, 11, 6, 2) },
    { id: "h2k9x4qd7a", name: "School festival 2026", owner, files: files(1, 14, 11, 0) },
    {
      id: "m5t8b3yc6e",
      name: "Training camp",
      owner,
      password: "password",
      files: files(12, 5, 3, 9),
    },
    { id: "r4n7v2wz8f", name: "Karaoke nights", owner, password: "password", files: files(10, 2) },
    { id: "c6j3g9pk5h", name: "Wallpapers", owner, files: [] },
  ];
}
