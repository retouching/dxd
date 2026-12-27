import type { ReactElement } from "react";
import type { AlbumAction } from "@/components/panel/albums/albumMenu";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { PasswordDialog } from "@/components/panel/PasswordDialog";
import { RenameDialog } from "@/components/panel/RenameDialog";
import { checkAlbumName } from "@/library/names";
import type { Library } from "@/library/types";

interface AlbumDialogProps {
  action: AlbumAction;
  library: Library;
  /** Something changed, and this message says what. */
  onDone: (message: string, action: AlbumAction) => void;
  onClose: () => void;
}

/** Asks what an action needs, then does it. */
export function AlbumDialog({ action, library, onDone, onClose }: AlbumDialogProps): ReactElement {
  const { id, name, visibility } = action.album;
  switch (action.name) {
    case "rename":
      return (
        <RenameDialog
          title="Rename the album"
          name={name}
          check={checkAlbumName}
          rename={async (next) => {
            await library.renameAlbum(id, next);
            onDone("The album has its new name.", action);
          }}
          onClose={onClose}
        />
      );
    case "password": {
      const locked = visibility === "private";
      return (
        <PasswordDialog
          title={locked ? `Change the password of ${name}` : `Add a password to ${name}`}
          text={
            locked
              ? "People who opened the album with the current password need the new one."
              : "Only people with the password can open the album. Its link stays the same."
          }
          kind="new"
          button={locked ? "Change it" : "Add the password"}
          running={locked ? "Changing…" : "Adding…"}
          send={async (password) => {
            await library.setAlbumPassword(id, password);
            onDone(locked ? "The album has its new password." : "The album is private.", action);
          }}
          onClose={onClose}
        />
      );
    }
    case "open":
      return (
        <ConfirmDialog
          title={`Make ${name} public?`}
          text="Everyone with the link can open the album. Its private files still ask for their own password."
          button="Make it public"
          running="Changing…"
          action={async () => {
            await library.setAlbumPassword(id, null);
            onDone("The album is public.", action);
          }}
          onClose={onClose}
        />
      );
    case "delete":
      return (
        <ConfirmDialog
          title={`Delete ${name}?`}
          text="Its link stops working. Its files stay online, in Files."
          button="Delete"
          running="Deleting…"
          action={async () => {
            await library.deleteAlbum(id);
            onDone("The album is deleted.", action);
          }}
          onClose={onClose}
        />
      );
  }
}
