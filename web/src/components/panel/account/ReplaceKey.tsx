import type { VNode } from "preact";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";

interface ReplaceKeyProps {
  replace: () => Promise<void>;
  onClose: () => void;
}

/** Asks before a new API key takes the place of the current one. */
export function ReplaceKey({ replace, onClose }: ReplaceKeyProps): VNode {
  return (
    <ConfirmDialog
      title="Replace the API key?"
      text="The current key stops working. ShareX needs a new config, and your other programs need the new key, to send files again."
      button="Replace it"
      running="Replacing…"
      action={replace}
      onClose={onClose}
    />
  );
}
