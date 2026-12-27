import type { ReactElement } from "react";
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
}: ConfirmDialogProps): ReactElement {
  return (
    <FormDialog
      title={title}
      text={<p>{text}</p>}
      values={{}}
      send={action}
      texts={{ button, running, failure: "It did not work. Try again." }}
      cautious
      onClose={onClose}
    />
  );
}
