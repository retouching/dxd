import type { ComponentChildren, VNode } from "preact";
import type { Refusals } from "@/account/password";
import { type CheckedFormOptions, useCheckedForm } from "@/components/form/useCheckedForm";
import { panelButton } from "@/components/panel/look";
import { PageBody } from "@/components/panel/PageBody";
import { PageFoot } from "@/components/panel/PageFoot";
import { UnsavedChanges } from "@/components/panel/UnsavedChanges";

interface PageFormProps<Values> extends Pick<CheckedFormOptions<Values>, "values" | "check"> {
  /** Something is not saved yet. */
  changed: boolean;
  /** An error with a message is shown next to the button. */
  save: (values: Values) => Promise<void>;
  /** The fields, with what is wrong in each one. */
  children: (refusals: Refusals<Values>) => ComponentChildren;
}

/** A form that is a whole page. Its button stays visible, and leaving with changes asks first. */
export function PageForm<Values extends object>({
  values,
  check,
  changed,
  save,
  children,
}: PageFormProps<Values>): VNode {
  const attempt = useCheckedForm({
    values,
    check,
    send: async (sent) => {
      await save(sent);
      return {};
    },
    failure: "Nothing was saved. Try again.",
    stays: true,
  });
  const refusals = { ...attempt.refusals };
  const mistakes = check(values);
  for (const name in refusals) {
    refusals[name] = mistakes[name]; // it goes away once the field is right
  }
  return (
    <>
      <form
        ref={attempt.form}
        noValidate
        onSubmit={attempt.onSubmit}
        className="flex min-h-0 grow flex-col"
      >
        <PageBody>{children(refusals)}</PageBody>
        <PageFoot>
          <div className="flex items-center justify-end gap-3">
            <p role="alert" className="text-alert mr-auto font-bold empty:hidden">
              {attempt.problem}
            </p>
            {changed && !attempt.problem && <p className="mr-auto">Not saved yet</p>}
            <button
              type="submit"
              aria-disabled={attempt.running}
              className={`${panelButton("main")} min-w-23`}
            >
              {attempt.running ? "Saving…" : "Save"}
            </button>
          </div>
        </PageFoot>
      </form>
      <UnsavedChanges unsaved={changed} />
    </>
  );
}
