import type { MockAccounts } from "../accounts";
import { type MockAnswer, type MockRequest, ok, refuse } from "../answer";
import { type MockAlbum, type MockFile, type MockLibrary, matches, page } from "../library";
import { idOf } from "./accounts";

const MISSING = refuse(404, "not_found", "Not found");

/** Answers a request of an admin about the files and the albums of everyone. */
export function contentRoutes(
  { method, path }: MockRequest,
  accounts: MockAccounts,
  library: MockLibrary,
): MockAnswer | undefined {
  const [, list, id] = /^\/v1\/admin\/(files|albums)(?:\/([^/?]+))?(?:\?|$)/.exec(path) ?? [];
  if (list === undefined) {
    return undefined;
  }
  if (method === "DELETE" && id !== undefined) {
    return library.remove(list === "files" ? "files" : "albums", id) ? ok(null) : MISSING;
  }
  const accountOf = (username: string | null): unknown => {
    const account = accounts.all.find((candidate) => candidate.username === username);
    return account ? { id: idOf(account), username } : null;
  };
  const describeFile = (file: MockFile): unknown => ({
    ...library.describeFile(file),
    storage: file.storage ?? "ssd",
    account: accountOf(file.owner),
    ip: file.owner === null ? (file.ip ?? "192.0.2.1") : null,
  });
  const describeAlbum = (album: MockAlbum): unknown => ({
    ...library.describeAlbum(album),
    account: accountOf(album.owner),
  });
  const { meta, items } =
    list === "files"
      ? page(path, library.files.filter(({ name }) => matches(path, name)).map(describeFile))
      : page(path, library.albums.filter(({ name }) => matches(path, name)).map(describeAlbum));
  return { status: 200, body: { data: items, meta } };
}
