import { type ReactElement, useId, useState } from "react";
import { DurationSelect } from "@/components/DurationSelect";
import { Check } from "@/components/form/Check";
import { FormDialog } from "@/components/panel/FormDialog";

const DAY = 86_400;
const WEEK = 7 * DAY;

/** Every duration, without a maximum. */
const FREE = { min_duration: DAY, max_duration: null, permanent: true };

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
}: SanctionDialogProps): ReactElement {
  const id = useId();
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
          <div className="grid gap-1">
            <label htmlFor={id} className="font-bold">
              For how long
            </label>
            <DurationSelect
              id={id}
              limits={FREE}
              value={choice.duration}
              onChange={(duration) => setChoice({ ...choice, duration })}
            />
          </div>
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
