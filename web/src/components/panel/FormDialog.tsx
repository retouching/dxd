import type { ComponentChildren, ComponentProps, VNode } from "preact";
import type { Refusals } from "@/account/password";
import { CheckedForm } from "@/components/form/CheckedForm";
import { Dialog } from "@/components/panel/Dialog";

interface FormDialogProps<Values extends object>
  extends Pick<ComponentProps<typeof CheckedForm<Values>>, "texts" | "cautious"> {
  title: string;
  /** What the action does, above the fields. */
  text?: ComponentChildren;
  values: Values;
  check?: (values: Values) => Refusals<Values>;
  /** What to do with the values. An error with a message stays in the dialog. */
  send: (values: Values) => Promise<void>;
  onClose: () => void;
  children?: (refusals: Refusals<Values>) => ComponentChildren;
}

/** A form in a window above the page. */
export function FormDialog<Values extends object>({
  title,
  text,
  values,
  check = () => ({}),
  send,
  texts,
  cautious = false,
  onClose,
  children = () => null,
}: FormDialogProps<Values>): VNode {
  return (
    <Dialog title={title} onClose={onClose}>
      {text && <div className="mt-2 grid gap-2 text-pretty">{text}</div>}
      <CheckedForm
        values={values}
        check={check}
        send={async (sent) => {
          await send(sent);
          return {};
        }}
        texts={texts}
        cautious={cautious}
        onCancel={onClose}
      >
        {children}
      </CheckedForm>
    </Dialog>
  );
}
