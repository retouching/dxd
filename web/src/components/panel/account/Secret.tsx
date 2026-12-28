import type { ReactElement } from "react";
import { panelButton } from "@/components/panel/look";
import { useCopy } from "@/components/useCopy";

const RESULTS = { copied: "Copied", refused: "Select it by hand" } as const;

interface SecretProps {
  /** What it is, after "Copy the". */
  name: string;
  value: string;
}

/** Something that only this person can see, with a button to copy it. */
export function Secret({ name, value }: SecretProps): ReactElement {
  const { result, copy } = useCopy(value);
  return (
    <div className="grid gap-2">
      <pre className="pixel-14 border-ink border-2 bg-white p-2.5 wrap-anywhere whitespace-pre-wrap select-all">
        {value}
      </pre>
      <button type="button" onClick={copy} className={panelButton("other")}>
        {result ? RESULTS[result] : `Copy the ${name}`}
      </button>
      <span role="status" className="sr-only">
        {result && RESULTS[result]}
      </span>
    </div>
  );
}
