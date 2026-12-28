import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { Field } from "@/components/form/Field";
import { FormDialog } from "@/components/panel/FormDialog";

interface RenameDialogProps {
  title: string;
  name: string;
  /** Finds what the server would refuse. */
  check: (name: string) => string | undefined;
  rename: (name: string) => Promise<void>;
  onClose: () => void;
}

export function RenameDialog({
  title,
  name: first,
  check,
  rename,
  onClose,
}: RenameDialogProps): VNode {
  const [name, setName] = useState(first);
  return (
    <FormDialog
      title={title}
      values={{ name }}
      check={({ name: typed }) => {
        const mistake = check(typed);
        return mistake === undefined ? {} : { name: mistake };
      }}
      send={(values) => rename(values.name)}
      texts={{ button: "Rename", running: "Renaming…", failure: "The name did not change." }}
      onClose={onClose}
    >
      {(refusals) => (
        <Field label="Name" name="name" value={name} onChange={setName} refusal={refusals.name} />
      )}
    </FormDialog>
  );
}
