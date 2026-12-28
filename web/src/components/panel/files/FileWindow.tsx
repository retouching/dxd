import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { FileDialog } from "@/components/panel/files/FileDialog";
import type { FILE_ACTIONS, OpenWindow } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import { ToPage } from "@/components/panel/window/ToPage";
import type { Library, ListedFile } from "@/library/types";

interface FileWindowProps {
  opened: OpenWindow<keyof typeof FILE_ACTIONS>;
  /** The files that the page shows. */
  visible: readonly ListedFile[];
  chosen: readonly ListedFile[];
  library: Library;
  onDone: (message: string) => void;
  onClose: () => void;
  /** Leaves an address that has no window. */
  toPage: () => Promise<void>;
}

/** The window of an action, for the file of its address or for the chosen files. */
export function FileWindow({
  opened: { action, item },
  visible,
  chosen,
  toPage,
  ...dialog
}: FileWindowProps): VNode {
  const [[first, ...others]] = useState(chosen); // the page forgets them when the action is over
  if (item !== undefined) {
    return (
      <Subject
        item={visible.find(({ id }) => id === item)}
        load={(signal) => dialog.library.file(item, signal)}
        onClose={dialog.onClose}
      >
        {(file) => <FileDialog action={action} files={[file]} {...dialog} />}
      </Subject>
    );
  }
  return first ? (
    <FileDialog action={action} files={[first, ...others]} {...dialog} />
  ) : (
    <ToPage open={toPage} />
  );
}
