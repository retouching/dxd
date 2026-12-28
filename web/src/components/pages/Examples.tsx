import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { Sample } from "@/components/pages/Sample";
import { tabLook } from "@/components/tabLook";
import { uploadExamples } from "@/pages/uploadExamples";

interface ExamplesProps {
  /** Where a program sends its files. */
  address: string;
  /** How long the file of the examples stays, in seconds. */
  duration: number;
}

/** The same upload in several languages, one at a time. */
export function Examples({ address, duration }: ExamplesProps): VNode {
  const [chosen, setChosen] = useState("curl");
  const examples = uploadExamples(address, duration);
  return (
    <div className="isolate">
      <fieldset
        aria-label="Language"
        className="relative z-1 flex min-w-0 gap-1.5 min-[360px]:px-2.5"
      >
        {examples.map(({ language }) => (
          <button
            key={language}
            type="button"
            aria-pressed={language === chosen}
            onClick={() => setChosen(language)}
            className={tabLook(language === chosen, "bg-white")}
          >
            {/* It always has the width of its bold name, so the choice of a tab does not move the others. */}
            <span
              data-text={language}
              className="grid justify-items-center whitespace-nowrap after:invisible after:h-0 after:font-bold after:content-[attr(data-text)]"
            >
              {language}
            </span>
          </button>
        ))}
      </fieldset>
      {examples
        .filter(({ language }) => language === chosen)
        .map(({ language, text }) => (
          <Sample key={language} name="example" text={text} />
        ))}
    </div>
  );
}
