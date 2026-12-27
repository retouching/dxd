import { readFile } from "@/api/answers";
import { hasCode } from "@/api/errors";
import type { Fields } from "@/api/fields";
import { readPage, request, requestAnswer, requestFields, requestList } from "@/api/request";
import type { WithSession } from "@/api/visitor";
import {
  type Album,
  AlbumLockedError,
  AlbumMissingError,
  CATEGORIES,
  type Gallery,
  type Library,
  type ListedFile,
  type OpenAlbum,
} from "@/library/types";

export function readListedFile(file: Fields): ListedFile {
  return {
    ...readFile(file),
    name: file.text("name"),
    category: file.choice("category", CATEGORIES),
    thumbnail_url: file.textOrNull("thumbnail_url"),
  };
}

export function readAlbum(album: Fields): Album {
  return {
    id: album.text("id"),
    url: album.text("url"),
    name: album.text("name"),
    visibility: album.choice("visibility", ["public", "private"]),
    file_count: album.number("file_count"),
  };
}

async function openAlbum(
  url: string,
  page: number,
  signal: AbortSignal,
  token?: string,
): Promise<OpenAlbum> {
  const options = { signal, ...(token !== undefined && { token }) };
  const answer = await requestAnswer("GET", `${url}?page=${page}`, options);
  const album = answer.object("data");
  return {
    album: readAlbum(album),
    files: readPage(answer, album.list("files"), readListedFile),
  };
}

export function accountLibrary(address: string, withAccount: WithSession): Library {
  const files = `${address}/v1/files`;
  const albums = `${address}/v1/albums`;
  type Method = "POST" | "PATCH" | "DELETE";

  async function change(
    method: Method,
    url: string,
    body?: Readonly<Record<string, unknown>>,
  ): Promise<void> {
    await withAccount((token) => request(method, url, { token, ...(body && { body }) }));
  }

  return {
    files: (query, signal) =>
      withAccount((token) =>
        requestList(`${address}/v1/me/files`, { token, query, signal, read: readListedFile }),
      ),
    file: async (id, signal) =>
      readListedFile(await requestFields("GET", `${files}/${encodeURIComponent(id)}`, { signal })),
    renameFile: (id, name) => change("PATCH", `${files}/${id}`, { name }),
    addFilePassword: (id, password) => change("POST", `${files}/${id}/password`, { password }),
    removeFilePassword: (id, password) =>
      change("POST", `${files}/${id}/password/remove`, { password }),
    deleteFile: async (id) => {
      try {
        await change("DELETE", `${files}/${id}`);
      } catch (error) {
        if (!hasCode(error, "not_found")) {
          throw error;
        }
      }
    },

    albums: (query, signal) =>
      withAccount((token) =>
        requestList(`${address}/v1/me/albums`, { token, query, signal, read: readAlbum }),
      ),
    album: (id, page, signal) =>
      withAccount((token) =>
        openAlbum(`${address}/v1/me/albums/${encodeURIComponent(id)}`, page, signal, token),
      ),
    createAlbum: async ({ name, password }) => {
      const body =
        password === null
          ? { name, visibility: "public" }
          : { name, visibility: "private", password };
      return readAlbum(
        await withAccount((token) => requestFields("POST", albums, { token, body })),
      );
    },
    renameAlbum: (id, name) => change("PATCH", `${albums}/${id}`, { name }),
    setAlbumPassword: (id, password) => change("PATCH", `${albums}/${id}`, { password }),
    deleteAlbum: (id) => change("DELETE", `${albums}/${id}`),
    addToAlbum: (id, added) => change("POST", `${albums}/${id}/files`, { files: added }),
    takeOutOfAlbum: (id, file) => change("DELETE", `${albums}/${id}/files/${file}`),
  };
}

/** The albums that people open with a link. It keeps the tokens of the private ones in memory. */
export function publicGallery(address: string): Gallery {
  const tokens = new Map<string, string>();
  const urlOf = (id: string): string => `${address}/v1/albums/${encodeURIComponent(id)}`;

  return {
    open: async (id, page, signal) => {
      try {
        return await openAlbum(urlOf(id), page, signal, tokens.get(id));
      } catch (error) {
        if (hasCode(error, "album_password_required")) {
          throw new AlbumLockedError();
        }
        throw hasCode(error, "not_found") ? new AlbumMissingError() : error;
      }
    },
    unlock: async (id, password) => {
      const url = `${urlOf(id)}/token`;
      tokens.set(id, (await requestFields("POST", url, { body: { password } })).text("token"));
    },
  };
}
