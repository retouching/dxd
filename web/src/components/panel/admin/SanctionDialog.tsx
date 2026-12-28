import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { Check } from "@/components/form/Check";
import { DurationField } from "@/components/panel/admin/DurationField";
import { FormDialog } from "@/components/panel/FormDialog";

const WEEK = 604_800;

interface SanctionChoice {
  /** In seconds. `null` never ends. */
  duration: number | null;
  /** The box of the option. */
  checked: boolean;
}

interface SanctionDialogProps {
  title: string;
  text: string;
  button: string;
  running: string;
  /** The label of a box, for something more. */
  option?: string;
  send: (choice: SanctionChoice) => Promise<void>;
  onClose: () => void;
}

/** Asks how long somebody cannot do something. */
export function SanctionDialog({
  title,
  text,
  button,
  running,
  option,
  send,
  onClose,
}: SanctionDialogProps): VNode {
  const [choice, setChoice] = useState<SanctionChoice>({ duration: WEEK, checked: false });
  return (
    <FormDialog
      title={title}
      text={<p>{text}</p>}
      values={choice}
      send={send}
      texts={{ button, running, failure: "It did not work. Try again." }}
      onClose={onClose}
    >
      {() => (
        <>
          <DurationField
            value={choice.duration}
            onChange={(duration) => setChoice({ ...choice, duration })}
          />
          {option && (
            <Check
              label={option}
              checked={choice.checked}
              onChange={(checked) => setChoice({ ...choice, checked })}
            />
          )}
        </>
      )}
    </FormDialog>
  );
}
