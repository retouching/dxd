import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { HomeLink } from "@/components/lost/HomeLink";
import { pickLine } from "@/components/lost/lines";
import { OtherButton } from "@/components/lost/OtherButton";
import { Stage } from "@/components/lost/Stage";
import type { SceneProps } from "@/components/lost/scenes";
import { useTyped } from "@/components/lost/useTyped";
import { Window } from "@/components/lost/Window";
import { nextMascot } from "@/mascots";

/** A visual novel: a mascot says that there is no page. */
export function Novel({ mascot, onMascot, controls }: SceneProps): VNode {
  const [line, setLine] = useState(() => pickLine(mascot.key));
  const { count, finish } = useTyped(line);
  const typing = count < line.length;

  function callNext(): void {
    const next = nextMascot(mascot);
    setLine(pickLine(next.key));
    onMascot(next);
  }

  return (
    <Window {...controls} className="max-w-[804px]">
      <Stage mascot={mascot} height={172} />
      <div className="border-ink relative grid gap-4 border-t-2 p-4 pt-8 min-[640px]:grid-cols-[1fr_auto] min-[640px]:gap-6">
        <p className="pixel-16 border-ink bg-accent-ink text-paper absolute -top-5 left-4 border-2 px-3 py-1 font-bold">
          {mascot.name}
        </p>
        <div className="relative pr-6">
          <p aria-live="polite" className="sr-only">
            {line}
          </p>
          <p aria-hidden="true" className="pixel-16 min-h-18 text-balance">
            {line.slice(0, count)}
            <span className="opacity-0">{line.slice(count)}</span>
          </p>
          <button
            type="button"
            aria-label="Hear something else"
            onClick={() => (typing ? finish() : setLine(pickLine(mascot.key, line)))}
            className="absolute inset-0 flex items-end justify-end"
          >
            {!typing && <span aria-hidden="true" className="pixel-arrow nudge" />}
          </button>
        </div>
        <div className="grid content-start gap-2 min-[640px]:w-52">
          <HomeLink />
          <OtherButton label="Call someone else" onClick={callNext} />
        </div>
      </div>
    </Window>
  );
}
