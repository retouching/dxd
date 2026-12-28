import type { VNode } from "preact";
import { FormDialog } from "@/components/panel/FormDialog";

interface ConfirmDialogProps {
  title: string;
  /** What happens after it. */
  text: string;
  button: string;
  running: string;
  action: () => Promise<void>;
  onClose: () => void;
}

/** Asks before something that cannot be restored. */
export function ConfirmDialog({
  title,
  text,
  button,
  running,
  action,
  onClose,
}: ConfirmDialogProps): VNode {
  return (
    <FormDialog
      title={title}
      text={<p>{text}</p>}
      values={{}}
      send={action}
      texts={{ button, running, failure: "It did not work. Try again." }}
      first="cancel"
      onClose={onClose}
    />
  );
}
