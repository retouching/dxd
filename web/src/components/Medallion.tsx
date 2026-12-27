import type { ReactElement } from "react";
import { RuneRing } from "@/components/RuneRing";
import { ringText } from "@/components/ringText";
import type { Mascot } from "@/mascots";

interface MedallionProps {
  mascot: Mascot;
  /** IDs of the files that are online, the last one first. */
  ids: readonly string[];
  turning: boolean;
}

export function Medallion({ mascot, ids, turning }: MedallionProps): ReactElement {
  return (
    <div className="relative aspect-square w-[calc(159px*1.5)] min-[480px]:w-[calc(159px*2)]">
      <img
        src={mascot.picture}
        width={159}
        height={159}
        fetchPriority="high"
        alt={`${mascot.name} in a magic circle`}
        className="size-full [image-rendering:pixelated]"
      />
      <RuneRing text={ringText(ids)} turning={turning} />
    </div>
  );
}
