import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import type { ListedFile } from "@/library/types";
import { formatCount } from "@/upload/format";

interface DeleteFilesProps {
  files: readonly Pick<ListedFile, "id" | "name">[];
  deleteFile: (id: string) => Promise<void>;
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Deletes files one by one, because the API has no route for several of them. */
export function DeleteFiles({ files, deleteFile, onDone, onClose }: DeleteFilesProps): VNode {
  const [deleted, setDeleted] = useState(0);
  const [only] = files;
  const alone = files.length === 1 && only;
  const report = (count: number): string =>
    count === 1 ? "1 file is deleted." : `${formatCount(count, "file")} are deleted.`;

  return (
    <ConfirmDialog
      title={alone ? `Delete ${only.name}?` : `Delete ${formatCount(files.length, "file")}?`}
      text={
        alone
          ? "Its link stops working at once. The file cannot be restored."
          : "Their links stop working at once. The files cannot be restored."
      }
      button={deleted === 0 ? "Delete" : "Delete the rest"}
      running={alone ? "Deleting…" : `Deleting ${deleted + 1} of ${files.length}…`}
      action={async () => {
        for (const { id } of files.slice(deleted)) {
          await deleteFile(id);
          setDeleted((count) => count + 1);
        }
        onDone(report(files.length));
      }}
      onClose={() => (deleted === 0 ? onClose() : onDone(report(deleted)))}
    />
  );
}
