import type { ReactElement } from "react";
import type { Mascot } from "@/mascots";

interface StageProps {
  mascot: Mascot;
  /** Height in pixels of the pictures. A taller figure is cut at the bottom. */
  height: number;
  /** Where the figure starts from the left side, or its center without a value. */
  left?: number;
}

/** A mascot in front of a magic circle. What is under the stage hides the end of the drawing. */
export function Stage({ mascot, height, left }: StageProps): ReactElement {
  const { figure, name, key, sky } = mascot;
  return (
    <div className="relative" style={{ height: `calc(${height} * var(--pixel))` }}>
      <div
        aria-hidden="true"
        className="sky absolute inset-0 overflow-hidden"
        style={{ backgroundImage: `url("${sky}")` }}
      >
        <div className="magic-circle absolute top-[calc(-10*var(--pixel))] left-[calc(50%-96*var(--pixel))]" />
      </div>
      <div className="absolute inset-0 [clip-path:inset(-100vmax_-100vmax_0)]">
        <img
          key={key}
          src={figure.picture}
          width={figure.width}
          height={figure.height}
          alt={name}
          draggable={false}
          className="rise absolute max-w-none [image-rendering:pixelated]"
          style={{
            width: `calc(${figure.width} * var(--pixel))`,
            height: `calc(${figure.height} * var(--pixel))`,
            top: `calc(${Math.max(6, height - figure.height)} * var(--pixel))`,
            left:
              left === undefined
                ? `calc(50% - ${Math.round(figure.width / 2)} * var(--pixel))`
                : `calc(${left} * var(--pixel))`,
          }}
        />
      </div>
    </div>
  );
}
