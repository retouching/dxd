import type { ReactElement } from "react";
import { AddToAlbum } from "@/components/panel/files/AddToAlbum";
import { DeleteFiles } from "@/components/panel/files/DeleteFiles";
import { PasswordDialog } from "@/components/panel/PasswordDialog";
import { RenameDialog } from "@/components/panel/RenameDialog";
import type { FILE_ACTIONS } from "@/components/panel/window/actions";
import { checkFileName } from "@/library/names";
import type { Library, ListedFile } from "@/library/types";

interface FileDialogProps {
  action: keyof typeof FILE_ACTIONS;
  /** Adding to an album and deleting take several files. The other actions take the first one. */
  files: readonly [ListedFile, ...ListedFile[]];
  library: Library;
  /** Something changed, and this message says what. */
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Asks what an action needs, then does it. */
export function FileDialog({
  action,
  files,
  library,
  onDone,
  onClose,
}: FileDialogProps): ReactElement {
  const [{ id, name }] = files;
  switch (action) {
    case "rename":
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
    case "password":
      return (
        <PasswordDialog
          title={`Add a password to ${name}`}
          text="Only people with the password can open the file. Its link changes, and the current one stops working."
          kind="new"
          button="Add the password"
          running="Adding…"
          send={async (password) => {
            await library.addFilePassword(id, password);
            onDone("The file is private.");
          }}
          onClose={onClose}
        />
      );
    case "public":
      return (
        <PasswordDialog
          title={`Make ${name} public`}
          text="Everyone with the link can open the file. Its link changes. Enter its current password to confirm."
          kind="current"
          button="Make it public"
          running="Changing…"
          send={async (password) => {
            await library.removeFilePassword(id, password);
            onDone("The file is public.");
          }}
          onClose={onClose}
        />
      );
    case "album":
      return <AddToAlbum files={files} library={library} onDone={onDone} onClose={onClose} />;
    case "delete":
      return (
        <DeleteFiles
          files={files}
          deleteFile={library.deleteFile}
          onDone={onDone}
          onClose={onClose}
        />
      );
  }
}
