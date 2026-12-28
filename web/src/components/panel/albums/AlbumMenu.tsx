import type { VNode } from "preact";
import type { Album } from "@/library/types";

/** What people can do with an album. */
export type AlbumAction = "rename" | "password" | "public" | "delete";

interface AlbumMenuProps {
  album: Album;
  /** The link of an action. The list of the albums and the page of an album have different ones. */
  link: (action: AlbumAction, label: string) => VNode;
}

/** The actions behind the button of an album. */
export function AlbumMenu({ album: { visibility }, link }: AlbumMenuProps): VNode {
  const locked = visibility === "private";
  return (
    <>
      {link("rename", "Rename")}
      {link("password", locked ? "Change the password" : "Add a password")}
      {locked && link("public", "Make public")}
      {link("delete", "Delete the album")}
    </>
  );
}
