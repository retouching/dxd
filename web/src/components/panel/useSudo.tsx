import type { VNode } from "preact";
import { useCallback, useState } from "preact/hooks";
import { type AccountSettings, SudoRequiredError } from "@/account/settings";
import type { Account } from "@/account/types";
import { SudoDialog } from "@/components/panel/SudoDialog";

/** Runs an action. When the server asks who is there, a dialog does too, and the action starts again. */
export type Confirmed = <T>(action: () => Promise<T>) => Promise<T>;

interface Question {
  resolve: () => void;
  reject: (reason: Error) => void;
}

interface Sudo {
  confirmed: Confirmed;
  /** The question, above everything else. */
  dialog: VNode | undefined;
}

export function useSudo(account: Account, confirm: AccountSettings["confirm"]): Sudo {
  const [question, setQuestion] = useState<Question>();
  const confirmed = useCallback<Confirmed>(async (action) => {
    try {
      return await action();
    } catch (error) {
      if (!(error instanceof SudoRequiredError)) {
        throw error;
      }
    }
    await new Promise<void>((resolve, reject) => setQuestion({ resolve, reject }));
    return await action();
  }, []);

  function close(): void {
    question?.reject(new Error("Nothing changed: you did not confirm that it is you."));
    setQuestion(undefined);
  }

  return {
    confirmed,
    dialog: question && (
      <SudoDialog
        account={account}
        confirm={confirm}
        onConfirmed={() => {
          question.resolve();
          setQuestion(undefined);
        }}
        onClose={close}
      />
    ),
  };
}
