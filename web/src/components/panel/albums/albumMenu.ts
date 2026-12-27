import type { MenuItem } from "@/components/panel/RowMenu";
import type { Album } from "@/library/types";

/** What people can do with an album. */
export interface AlbumAction {
  name: "rename" | "password" | "open" | "delete";
  album: Album;
}

/** The actions behind the button of an album. */
export function albumMenu(
  album: Album,
  onAction: (action: AlbumAction) => void,
): readonly MenuItem[] {
  const locked = album.visibility === "private";
  return [
    { label: "Rename", onSelect: () => onAction({ name: "rename", album }) },
    {
      label: locked ? "Change the password" : "Add a password",
      onSelect: () => onAction({ name: "password", album }),
    },
    ...(locked
      ? [{ label: "Make public", onSelect: () => onAction({ name: "open", album }) }]
      : []),
    {
      label: "Delete the album",
      danger: true,
      onSelect: () => onAction({ name: "delete", album }),
    },
  ];
}
