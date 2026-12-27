/** What `DeleteByLink` rejects with when no file has this code. */
export class InvalidLinkError extends Error {
  constructor() {
    super("This deletion link does not work.");
    this.name = "InvalidLinkError";
  }
}

/** Deletes the file of a deletion link. It rejects with an InvalidLinkError, or with an error whose message can be shown. */
export type DeleteByLink = (code: string) => Promise<void>;
