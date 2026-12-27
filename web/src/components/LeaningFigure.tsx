import type { ReactElement } from "react";
import type { Mascot } from "@/mascots";

/** A mascot who leans on the top of the panel that comes next. */
export function LeaningFigure({ mascot: { figure, name } }: { mascot: Mascot }): ReactElement {
  return (
    <div
      className={`relative ${figure.over ? "z-10" : "[clip-path:inset(-100vmax_-100vmax_0)]"}`}
      style={{ height: `calc(${figure.height - figure.sink} * var(--pixel))` }}
    >
      <img
        src={figure.picture}
        width={figure.width}
        height={figure.height}
        fetchPriority="high"
        alt={name}
        draggable={false}
        className="absolute top-0 max-w-none [image-rendering:pixelated]"
        style={{
          width: `calc(${figure.width} * var(--pixel))`,
          height: `calc(${figure.height} * var(--pixel))`,
          left: `calc(50% - ${figure.middle} * var(--pixel))`,
        }}
      />
    </div>
  );
}
