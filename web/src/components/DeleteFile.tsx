import type { VNode } from "preact";
import { useRef, useState } from "preact/hooks";
import type { Account } from "@/account/types";
import { buttonLook } from "@/components/buttonLook";
import { Page } from "@/components/Page";
import { flushSync } from "@/library/flushSync";
import type { Mascot } from "@/mascots";
import { Link } from "@/router/Link";
import { type DeleteByLink, InvalidLinkError } from "@/upload/deletion";
import type { SiteConfig } from "@/upload/types";

type Step = { name: "asking"; refusal?: string } | { name: "deleting" | "deleted" | "invalid" };

const RESULTS = {
  deleted: { title: "The file is deleted", text: "Its link no longer works." },
  invalid: {
    title: "This deletion link does not work",
    text: "The link is incomplete, or its file is no longer online.",
  },
} as const;

const SIZE = "grid min-h-11 grid-cols-1 place-items-center px-4";

interface DeleteFileProps {
  config: SiteConfig;
  account: Account | null;
  /** Closes the session and shows the page without the account. */
  logOut: () => Promise<void>;
  mascot: Mascot;
  /** The secret code of the link. */
  code: string;
  deleteByLink: DeleteByLink;
}

/** The page of a deletion link. Opening it deletes nothing: somebody has to confirm. */
export function DeleteFile({
  config,
  account,
  logOut,
  mascot,
  code,
  deleteByLink,
}: DeleteFileProps): VNode {
  const [step, setStep] = useState<Step>(code ? { name: "asking" } : { name: "invalid" });
  const title = useRef<HTMLHeadingElement>(null);
  const deleting = step.name === "deleting";

  /** The focus goes to the title, because the button that had it is gone. */
  function end(name: keyof typeof RESULTS): void {
    flushSync(() => setStep({ name }));
    title.current?.focus();
  }

  async function confirm(): Promise<void> {
    if (deleting) {
      return;
    }
    setStep({ name: "deleting" });
    try {
      await deleteByLink(code);
      end("deleted");
    } catch (error) {
      if (error instanceof InvalidLinkError) {
        end("invalid");
        return;
      }
      const refusal = error instanceof Error ? error.message : "The file was not deleted.";
      setStep({ name: "asking", refusal });
    }
  }

  if (step.name === "deleted" || step.name === "invalid") {
    return (
      <Page
        config={config}
        account={account}
        logOut={logOut}
        mascot={mascot}
        busy={false}
        label="Deletion"
      >
        <h2 ref={title} tabIndex={-1} className="pixel-16 font-bold outline-none">
          {RESULTS[step.name].title}
        </h2>
        <p className="mt-2">{RESULTS[step.name].text}</p>
        <Link to="/" className={`${buttonLook("main")} ${SIZE} mt-4`}>
          <span className="w-even">Go to the home page</span>
        </Link>
      </Page>
    );
  }
  return (
    <Page
      config={config}
      account={account}
      logOut={logOut}
      mascot={mascot}
      busy={deleting}
      label="Deletion"
    >
      <h2 className="pixel-16 font-bold">Delete this file?</h2>
      <p className="mt-2">
        Its link stops working, and the file cannot be restored. To delete it later, save the
        address of this page.
      </p>
      <p role="alert" className="text-alert mt-2 font-bold empty:hidden">
        {step.name === "asking" && step.refusal}
      </p>
      <div className="mt-4 grid gap-2 min-[480px]:grid-cols-2">
        <button
          type="button"
          onClick={confirm}
          aria-disabled={deleting}
          className={`${buttonLook("main")} ${SIZE}`}
        >
          <span className="w-even">{deleting ? "Deleting…" : "Delete the file"}</span>
        </button>
        <Link to="/" className={`${buttonLook("other")} ${SIZE}`}>
          <span className="w-even">Keep it</span>
        </Link>
      </div>
    </Page>
  );
}
