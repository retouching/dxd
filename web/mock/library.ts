import type { ListedFile } from "@/library/types";
import type { Visibility } from "@/upload/types";
import { field, type MockAnswer, type MockRequest, ok, refuse, seconds } from "./answer";

/** A file that is already online. */
export interface MockFile {
  id: string;
  name: string;
  /** The username of its account. A file without an account has the address of its sender. */
  owner: string | null;
  ip?: string;
  storage?: string;
  size?: number;
  category?: ListedFile["category"];
  /** Makes it private. */
  password?: string | undefined;
  uploaded_at?: number;
  expires_at?: number | null;
  thumbnail?: string;
}

export interface MockAlbum {
  id: string;
  name: string;
  owner: string;
  password?: string | undefined;
  /** The IDs of its files. */
  files: readonly string[];
  created_at?: number;
}

type Route = (request: MockRequest, ...parts: string[]) => MockAnswer;

const MEDIA = ["image", "video", "audio"];
/** Files that browsers show. The server decides from their type, which the mock does not know. */
const INLINE = /\.(jpe?g|png|webp|gif|svg|pdf|txt|csv|md)$/i;
const MISSING = refuse(404, "not_found", "Not found");
const INVALID = refuse(422, "validation_failed", "Invalid request", { errors: [] });

/** One page of a list, like the API sends it. */
export function page(
  path: string,
  items: readonly unknown[],
): {
  meta: { page: number; per_page: number; total: number };
  items: readonly unknown[];
} {
  const query = new URLSearchParams(path.split("?")[1]);
  const number = Number(query.get("page") ?? 1);
  const size = Number(query.get("per_page") ?? 50);
  return {
    meta: { page: number, per_page: size, total: items.length },
    items: items.slice((number - 1) * size, number * size),
  };
}

/** Whether a name has every word of the search of a list. */
export function matches(path: string, name: string): boolean {
  const words = new URLSearchParams(path.split("?")[1]).get("q") ?? "";
  const plain = (text: string): string =>
    text.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase();
  return plain(words)
    .split(/\s+/)
    .every((word) => plain(name).includes(word));
}

function extensionOf(name: string): string {
  return /\.([a-z0-9]+)$/i.exec(name)?.[1]?.toLowerCase() ?? "";
}

/** The address of the content of a file. */
function contentOf({ id, name }: MockFile): string {
  const extension = extensionOf(name);
  return `https://files.example.com/${id}${extension && `.${extension}`}`;
}

/** The files and the albums that are online, and the routes of docs/api.md for the ones of an account. */
export class MockLibrary {
  /** The most recent first. */
  files: readonly MockFile[];
  albums: readonly MockAlbum[];
  #count = 0;

  constructor(files: readonly MockFile[], albums: readonly MockAlbum[]) {
    this.files = files;
    this.albums = albums;
  }

  add(file: MockFile): void {
    this.files = [file, ...this.files];
  }

  /** Keeps what an account has when its username changes. */
  renameOwner(before: string, owner: string): void {
    this.files = this.files.map((file) => (file.owner === before ? { ...file, owner } : file));
    this.albums = this.albums.map((album) =>
      album.owner === before ? { ...album, owner } : album,
    );
  }

  deleteFilesOf(owner: string): void {
    this.files = this.files.filter((file) => file.owner !== owner);
  }

  /** Deletes a file or an album of anybody. */
  remove(list: "files" | "albums", id: string): boolean {
    const before = this[list].length;
    if (list === "files") {
      this.files = this.files.filter((file) => file.id !== id);
    } else {
      this.albums = this.albums.filter((album) => album.id !== id);
    }
    return this[list].length < before;
  }

  /** The storage that an account uses. */
  used(owner: string): number {
    return this.files
      .filter((file) => file.owner === owner)
      .reduce((sum, { size = 1000 }) => sum + size, 0);
  }

  describeFile(file: MockFile): Record<string, unknown> {
    const { id, name, size = 1000, category = "other", password, thumbnail } = file;
    const visibility: Visibility = password === undefined ? "public" : "private";
    return {
      id,
      url: visibility === "private" ? `https://private.example.com/${id}` : contentOf(file),
      thumbnail_state: thumbnail === undefined ? "none" : "ready",
      thumbnail_url: visibility === "private" ? null : (thumbnail ?? null),
      name,
      extension: extensionOf(name),
      type: "application/octet-stream",
      category,
      size,
      visibility,
      inline: INLINE.test(name),
      uploaded_at: file.uploaded_at ?? seconds(),
      expires_at: file.expires_at ?? null,
    };
  }

  describeAlbum(album: MockAlbum): Record<string, unknown> {
    const { id, name, password, created_at = seconds() } = album;
    return {
      id,
      url: `${window.location.origin}/album/${id}`,
      name,
      visibility: password === undefined ? "public" : "private",
      file_count: this.#filesOf(album).length,
      created_at,
    };
  }

  #filesOf(album: MockAlbum): readonly MockFile[] {
    return album.files.flatMap((id) => this.files.find((file) => file.id === id) ?? []);
  }

  #open(path: string, album: MockAlbum): MockAnswer {
    const { meta, items } = page(
      path,
      this.#filesOf(album).map((file) => this.describeFile(file)),
    );
    return {
      status: 200,
      body: { data: { ...this.describeAlbum(album), files: items }, meta },
    };
  }

  /** Answers somebody who has the link of a file or of an album. */
  anyone(request: MockRequest): MockAnswer | undefined {
    const { method, path, body } = request;
    const [, id, rest = ""] = /^\/v1\/files\/([^/?]+)(\/token)?$/.exec(path) ?? [];
    if (id === undefined || method !== (rest ? "POST" : "GET")) {
      return this.#anyAlbum(request);
    }
    const file = this.files.find((candidate) => candidate.id === id);
    if (!file || (rest && file.password === undefined)) {
      return MISSING;
    }
    if (!rest) {
      return ok(this.describeFile(file));
    }
    return file.password === field(body, "password")
      ? ok({
          token: `file ${id}`,
          expires_at: seconds() + 300,
          url: `${contentOf(file)}?token=example`,
          thumbnail_url: null,
        })
      : refuse(403, "file_password_wrong", "Wrong password");
  }

  #anyAlbum({ method, path, token, body }: MockRequest): MockAnswer | undefined {
    const [, id, rest = ""] = /^\/v1\/albums\/([^/?]+)(\/token)?(?:\?|$)/.exec(path) ?? [];
    if (id === undefined || method !== (rest ? "POST" : "GET")) {
      return undefined;
    }
    const album = this.albums.find((candidate) => candidate.id === id);
    if (!album) {
      return MISSING;
    }
    const expected = `album ${id} ${album.password}`;
    if (rest) {
      return album.password === field(body, "password")
        ? ok({ token: expected, expires_at: seconds() + 21_600 })
        : refuse(403, "album_password_wrong", "Wrong password");
    }
    return album.password === undefined || token === expected
      ? this.#open(path, album)
      : refuse(401, "album_password_required", "This album needs its password");
  }

  /** Answers a request about the files and the albums of an account, or does nothing for another one. */
  own(request: MockRequest, owner: string): MockAnswer | undefined {
    const file = (id: string): MockFile | undefined =>
      this.files.find((candidate) => candidate.id === id && candidate.owner === owner);
    const album = (id: string): MockAlbum | undefined =>
      this.albums.find((candidate) => candidate.id === id && candidate.owner === owner);
    const change = (id: string, next: Partial<MockFile>): MockAnswer => {
      const before = file(id);
      if (!before) {
        return MISSING;
      }
      const after = { ...before, ...next };
      this.files = this.files.map((candidate) => (candidate === before ? after : candidate));
      return ok(this.describeFile(after));
    };
    const changeAlbum = (id: string, next: Partial<MockAlbum>): MockAnswer => {
      const before = album(id);
      if (!before) {
        return MISSING;
      }
      const after = { ...before, ...next };
      this.albums = this.albums.map((candidate) => (candidate === before ? after : candidate));
      return ok(this.describeAlbum(after));
    };

    const routes: readonly (readonly [RegExp, Route])[] = [
      [
        /^GET \/v1\/me\/files$/,
        ({ path }) => {
          const found = this.files.filter(
            (item) => item.owner === owner && matches(path, item.name),
          );
          const { meta, items } = page(
            path,
            found.map((item) => this.describeFile(item)),
          );
          return { status: 200, body: { data: items, meta } };
        },
      ],
      [
        /^DELETE \/v1\/me\/files$/,
        () => {
          this.deleteFilesOf(owner);
          return ok(null);
        },
      ],
      [
        /^PATCH \/v1\/files\/([^/]+)$/,
        ({ body }, id = "") => {
          const name = field(body, "name");
          return typeof name === "string" && name !== "" && !/[/\\]/.test(name)
            ? change(id, { name })
            : INVALID;
        },
      ],
      [
        /^DELETE \/v1\/files\/([^/]+)$/,
        (_, id = "") => {
          const gone = file(id);
          this.files = this.files.filter((candidate) => candidate !== gone);
          return gone ? ok(null) : MISSING;
        },
      ],
      [
        /^POST \/v1\/files\/([^/]+)\/password$/,
        ({ body }, id = "") => {
          const password = String(field(body, "password"));
          if (file(id)?.password !== undefined) {
            return refuse(409, "file_password_already_set", "This file already has a password");
          }
          return password.length < 8 ? INVALID : change(id, { password });
        },
      ],
      [
        /^POST \/v1\/files\/([^/]+)\/password\/remove$/,
        ({ body }, id = "") => {
          if (file(id)?.password !== field(body, "password")) {
            return refuse(403, "file_password_wrong", "Wrong password");
          }
          return change(id, { password: undefined });
        },
      ],
      [
        /^GET \/v1\/me\/albums$/,
        ({ path }) => {
          const found = this.albums.filter(
            (item) => item.owner === owner && matches(path, item.name),
          );
          const { meta, items } = page(
            path,
            found.map((item) => this.describeAlbum(item)),
          );
          return { status: 200, body: { data: items, meta } };
        },
      ],
      [
        /^GET \/v1\/me\/albums\/([^/]+)$/,
        ({ path }, id = "") => {
          const found = album(id);
          return found ? this.#open(path, found) : MISSING;
        },
      ],
      [
        /^POST \/v1\/albums$/,
        ({ body }) => {
          const [name, password] = [field(body, "name"), field(body, "password")];
          const isPrivate = field(body, "visibility") === "private";
          if (typeof name !== "string" || isPrivate !== (typeof password === "string")) {
            return INVALID;
          }
          this.#count += 1;
          const added: MockAlbum = {
            id: `album-${this.#count}`,
            name,
            owner,
            files: [],
            created_at: seconds(),
            ...(typeof password === "string" && { password }),
          };
          this.albums = [added, ...this.albums];
          return { ...ok(this.describeAlbum(added)), status: 201 };
        },
      ],
      [
        /^PATCH \/v1\/albums\/([^/]+)$/,
        ({ body }, id = "") => {
          const [name, password] = [field(body, "name"), field(body, "password")];
          return changeAlbum(id, {
            ...(typeof name === "string" && { name }),
            ...(typeof password === "string" && { password }),
            ...(password === null && { password: undefined }),
          });
        },
      ],
      [
        /^DELETE \/v1\/albums\/([^/]+)$/,
        (_, id = "") => {
          const gone = album(id);
          this.albums = this.albums.filter((candidate) => candidate !== gone);
          return gone ? ok(null) : MISSING;
        },
      ],
      [
        /^POST \/v1\/albums\/([^/]+)\/files$/,
        ({ body }, id = "") => {
          const added = field(body, "files");
          const ids = Array.isArray(added) ? added.map(String) : [];
          const before = album(id);
          if (!before || ids.some((item) => !file(item))) {
            return MISSING;
          }
          if (ids.length === 0 || ids.length > 100) {
            return INVALID;
          }
          return ids.every((item) => MEDIA.includes(file(item)?.category ?? "other"))
            ? changeAlbum(id, { files: [...new Set([...before.files, ...ids])] })
            : refuse(422, "file_not_media", "Albums only take images, videos and sounds");
        },
      ],
      [
        /^DELETE \/v1\/albums\/([^/]+)\/files\/([^/]+)$/,
        (_, id = "", gone = "") => {
          const before = album(id);
          return before?.files.includes(gone)
            ? changeAlbum(id, { files: before.files.filter((item) => item !== gone) })
            : MISSING;
        },
      ],
    ];

    const line = `${request.method} ${request.path.split("?")[0]}`;
    for (const [pattern, answer] of routes) {
      const match = pattern.exec(line);
      if (match) {
        return answer(request, ...match.slice(1));
      }
    }
    return undefined;
  }
}
