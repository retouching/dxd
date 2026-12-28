import type { VNode } from "preact";
import { SmallButton } from "@/components/SmallButton";
import { useCopy } from "@/components/useCopy";

const RESULTS = { copied: "Copied", refused: "Not copied" } as const;

interface SampleProps {
  /** What it is, after "Copy the". Nobody copies an example without it. */
  name?: string;
  text: string;
}

/** A piece of code. */
export function Sample({ name, text }: SampleProps): VNode {
  return (
    <div className="grid grid-cols-1 gap-2">
      <pre
        translate={false}
        className="pixel-14 border-ink border-2 bg-white p-2.5 wrap-anywhere whitespace-pre-wrap"
      >
        {text}
      </pre>
      {name && <Copy name={name} text={text} />}
    </div>
  );
}

function Copy({ name, text }: Required<SampleProps>): VNode {
  const { result, copy } = useCopy(text);
  return (
    <div>
      <SmallButton label={result ? RESULTS[result] : `Copy the ${name}`} onClick={copy} />
      <span role="status" className="sr-only">
        {result && RESULTS[result]}
      </span>
    </div>
  );
}
