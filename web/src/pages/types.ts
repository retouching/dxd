/** The pages that admins write, in the order of the links. */
export const PAGE_NAMES = ["faq", "privacy", "terms"] as const;

export type PageName = (typeof PAGE_NAMES)[number];

export const PAGE_TITLES: Readonly<Record<PageName, string>> = {
  faq: "FAQ",
  privacy: "Privacy",
  terms: "Terms",
};

export interface TextPage {
  name: PageName;
  content: string;
  updated_at: number;
}

/** Reads a page that is online. It rejects with an error whose message can be shown. */
export type LoadPage = (name: PageName, signal: AbortSignal) => Promise<TextPage>;
