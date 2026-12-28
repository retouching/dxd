import type { Album, ListedFile, LoadList } from "@/library/types";

/** The account of a file or of an album. */
export interface Owner {
  id: string;
  username: string;
}

export interface SiteFile extends ListedFile {
  /** The name of its storage. */
  storage: string;
  /** A file that somebody sent without an account has the address of its sender. */
  sender: { account: Owner } | { ip: string };
}

export interface SiteAlbum extends Album {
  account: Owner;
}

/** How many items an account has. */
export interface OwnedCounts {
  files: number;
  albums: number;
}

/** The files and the albums of everyone. Every function rejects with an error whose message can be shown. */
export interface SiteContent {
  files: LoadList<SiteFile>;
  /** Lists the files of one account, from its ID. */
  filesOf: (account: string) => LoadList<SiteFile>;
  /** The name of a file, for a window that a link opened. */
  file: (id: string, signal: AbortSignal) => Promise<Pick<SiteFile, "id" | "name">>;
  deleteFile: (id: string) => Promise<void>;
  albums: LoadList<SiteAlbum>;
  albumsOf: (account: string) => LoadList<SiteAlbum>;
  deleteAlbum: (id: string) => Promise<void>;
  count: (account: string, signal: AbortSignal) => Promise<OwnedCounts>;
}
