import type { SiteAlbum, SiteContent, SiteFile } from "@/admin/content";
import type { AccountCalls } from "@/api/accountCalls";
import type { Fields } from "@/api/fields";
import { readAlbum, readListedFile } from "@/api/library";

function readOwner(account: Fields): SiteAlbum["account"] {
  return { id: account.text("id"), username: account.text("username") };
}

function readSiteFile(file: Fields): SiteFile {
  const account = file.objectOrNull("account");
  return {
    ...readListedFile(file),
    storage: file.text("storage"),
    sender: account ? { account: readOwner(account) } : { ip: file.text("ip") },
  };
}

function readSiteAlbum(album: Fields): SiteAlbum {
  return { ...readAlbum(album), account: readOwner(album.object("account")) };
}

export function siteContent(
  address: string,
  { pages, read, remove, total }: AccountCalls,
): SiteContent {
  const [files, albums] = [`${address}/v1/admin/files`, `${address}/v1/admin/albums`];
  return {
    files: pages(files, readSiteFile),
    filesOf: (account) => pages(files, readSiteFile, { account }),
    file: async (id, signal) =>
      readListedFile(await read(`${address}/v1/files/${encodeURIComponent(id)}`, signal)),
    deleteFile: (id) => remove(`${files}/${encodeURIComponent(id)}`),
    albums: pages(albums, readSiteAlbum),
    albumsOf: (account) => pages(albums, readSiteAlbum, { account }),
    deleteAlbum: (id) => remove(`${albums}/${encodeURIComponent(id)}`),
    count: async (account, signal) => {
      const [ofFiles, ofAlbums] = await Promise.all([
        total(files, { account }, signal),
        total(albums, { account }, signal),
      ]);
      return { files: ofFiles, albums: ofAlbums };
    },
  };
}
