import type { ReactElement } from "react";
import { SmallButton } from "@/components/SmallButton";

interface PendingFilesProps {
  files: readonly File[];
  onUpload: () => void;
  onCancel: () => void;
}

/** Files that were added before their password. */
export function PendingFiles({ files, onUpload, onCancel }: PendingFilesProps): ReactElement {
  const count = files.length === 1 ? "1 file" : `${files.length} files`;
  return (
    <div className="border-ink mx-4 grid gap-3 border-t-2 border-dotted py-4 min-[480px]:mx-5">
      <p className="wrap-anywhere">
        <b>{files.map(({ name }) => name).join(", ")}</b>
      </p>
      <div className="flex flex-wrap gap-2">
        <SmallButton main label={`Upload ${count}`} onClick={onUpload} />
        <SmallButton label="Cancel" name={`Cancel ${count}`} onClick={onCancel} />
      </div>
    </div>
  );
}
