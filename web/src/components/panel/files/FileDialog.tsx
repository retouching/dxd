import type { ReactElement } from "react";
import { AddToAlbum } from "@/components/panel/files/AddToAlbum";
import { DeleteFiles } from "@/components/panel/files/DeleteFiles";
import { PasswordDialog } from "@/components/panel/PasswordDialog";
import { RenameDialog } from "@/components/panel/RenameDialog";
import { checkFileName } from "@/library/names";
import type { Library, ListedFile } from "@/library/types";

/** What people can do with files. */
export type FileAction =
  | { name: "rename" | "lock" | "unlock"; file: ListedFile }
  | { name: "album" | "delete"; files: readonly ListedFile[] };

interface FileDialogProps {
  action: FileAction;
  library: Library;
  /** Something changed, and this message says what. */
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Asks what an action needs, then does it. */
export function FileDialog({ action, library, onDone, onClose }: FileDialogProps): ReactElement {
  switch (action.name) {
    case "rename": {
      const { id, name } = action.file;
      return (
        <RenameDialog
          title="Rename the file"
          name={name}
          check={checkFileName}
          rename={async (next) => {
            await library.renameFile(id, next);
            onDone("The file has its new name.");
          }}
          onClose={onClose}
        />
      );
    }
    case "lock":
      return (
        <PasswordDialog
          title={`Add a password to ${action.file.name}`}
          text="Only people with the password can open the file. Its link changes, and the current one stops working."
          kind="new"
          button="Add the password"
          running="Adding…"
          send={async (password) => {
            await library.addFilePassword(action.file.id, password);
            onDone("The file is private.");
          }}
          onClose={onClose}
        />
      );
    case "unlock":
      return (
        <PasswordDialog
          title={`Make ${action.file.name} public`}
          text="Everyone with the link can open the file. Its link changes. Enter its current password to confirm."
          kind="current"
          button="Make it public"
          running="Changing…"
          send={async (password) => {
            await library.removeFilePassword(action.file.id, password);
            onDone("The file is public.");
          }}
          onClose={onClose}
        />
      );
    case "album":
      return (
        <AddToAlbum files={action.files} library={library} onDone={onDone} onClose={onClose} />
      );
    case "delete":
      return (
        <DeleteFiles
          files={action.files}
          deleteFile={library.deleteFile}
          onDone={onDone}
          onClose={onClose}
        />
      );
  }
}
