import type { StoredFile, Visibility } from "@/upload/types";

/** One page of a list. */
export interface Page<Item> {
  items: readonly Item[];
  /** From 1. */
  number: number;
  /** Items per page. */
  size: number;
  /** Items of every page. */
  total: number;
}

export interface ListQuery {
  page: number;
  /** Words of the names to find, or an empty text. */
  search: string;
}

export type LoadList<Item> = (query: ListQuery, signal: AbortSignal) => Promise<Page<Item>>;

export const CATEGORIES = ["image", "video", "audio", "document", "other"] as const;

export interface ListedFile extends StoredFile {
  name: string;
  category: (typeof CATEGORIES)[number];
  /** The address of a small image. The one of a private file needs its password. */
  thumbnail_url: string | null;
}

export interface Album {
  id: string;
  /** The page that anyone can open. */
  url: string;
  name: string;
  visibility: Visibility;
  file_count: number;
}

export interface NewAlbum {
  name: string;
  /** Makes the album private. */
  password: string | null;
}

/** An album with one page of its files. */
export interface OpenAlbum {
  album: Album;
  files: Page<ListedFile>;
}

/** The files and the albums of the account. Every function rejects with an error whose message can be shown. */
export interface Library {
  files: LoadList<ListedFile>;
  file: (id: string, signal: AbortSignal) => Promise<ListedFile>;
  renameFile: (id: string, name: string) => Promise<void>;
  addFilePassword: (id: string, password: string) => Promise<void>;
  /** Makes a private file public. It needs the password of the file. */
  removeFilePassword: (id: string, password: string) => Promise<void>;
  /** Also resolves when the file is already gone. */
  deleteFile: (id: string) => Promise<void>;

  albums: LoadList<Album>;
  album: (id: string, page: number, signal: AbortSignal) => Promise<OpenAlbum>;
  createAlbum: (album: NewAlbum) => Promise<Album>;
  renameAlbum: (id: string, name: string) => Promise<void>;
  /** Replaces the password. `null` makes the album public. */
  setAlbumPassword: (id: string, password: string | null) => Promise<void>;
  deleteAlbum: (id: string) => Promise<void>;
  addToAlbum: (id: string, files: readonly string[]) => Promise<void>;
  takeOutOfAlbum: (id: string, file: string) => Promise<void>;
}

/** What `Gallery` rejects with when an album needs its password. */
export class AlbumLockedError extends Error {
  constructor() {
    super("This album needs its password.");
    this.name = "AlbumLockedError";
  }
}

/** What `Gallery` rejects with when no album has this ID. */
export class AlbumMissingError extends Error {
  constructor() {
    super("This album does not exist.");
    this.name = "AlbumMissingError";
  }
}

/** The albums of everyone, for people who have their link. */
export interface Gallery {
  open: (id: string, page: number, signal: AbortSignal) => Promise<OpenAlbum>;
  /** Opens a private album until the page closes. */
  unlock: (id: string, password: string) => Promise<void>;
}

/** What anyone who has the link of a file can read, even without its password. */
export interface SharedFile {
  /** The content of a public file, or the page of a private one. */
  url: string;
  name: string;
  type: string;
  size: number;
  visibility: Visibility;
  /** Browsers show the file. They download the other ones, such as videos. */
  inline: boolean;
}

/** What `SharedFiles` rejects with when no file has this ID. */
export class FileMissingError extends Error {
  constructor() {
    super("This file does not exist.");
    this.name = "FileMissingError";
  }
}

/** The files of everyone, for people who have their link. */
export interface SharedFiles {
  open: (id: string, signal: AbortSignal) => Promise<SharedFile>;
  /** Gives the address of the content of a private file. */
  unlock: (id: string, password: string) => Promise<string>;
}
