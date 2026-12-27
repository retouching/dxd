/** The lists of the panel that say how many items they have. */
export type CountedList =
  "files" | "albums" | "allAccounts" | "allFiles" | "allAlbums" | "invites" | "blocks";

/** The number of items of each list. A list that did not answer is missing. */
export type Counts = Readonly<Partial<Record<CountedList, number>>>;
