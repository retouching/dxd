import { Link } from "@tanstack/react-router";
import type { ReactElement } from "react";
import type { Mascot } from "@/mascots";

interface LeaningFigureProps {
  mascot: Mascot;
  /** Writes the name of the site beside the mascot, on the edge of the panel. */
  named?: boolean;
}

/** A mascot who leans on the top of the panel that comes next. */
export function LeaningFigure({ mascot, named = false }: LeaningFigureProps): ReactElement {
  const { figure } = mascot;
  const [column, row] = figure.beside;
  return (
    <div
      className={`relative ${figure.over ? "z-10" : "[clip-path:inset(-100vmax_-100vmax_0)]"}`}
      style={{ height: pixels(figure.height - figure.sink) }}
    >
      {named ? (
        <div className="flex h-full items-end justify-center-safe">
          <div className="relative h-full shrink-0" style={{ width: pixels(column - figure.left) }}>
            <Picture mascot={mascot} left={pixels(-figure.left)} />
          </div>
          <Link
            to="/"
            translate="no"
            className="site-title w-even relative max-w-none shrink-0 text-[2.6875rem] min-[360px]:text-[4.03125rem] min-[640px]:text-[5.375rem]"
            style={{ marginBottom: pixels(row) }}
          >
            dxd.moe
          </Link>
        </div>
      ) : (
        <Picture mascot={mascot} left={`calc(50% - ${pixels(figure.middle)})`} />
      )}
    </div>
  );
}

function Picture({ mascot, left }: { mascot: Mascot; left: string }): ReactElement {
  const { figure, name } = mascot;
  return (
    <img
      src={figure.picture}
      width={figure.width}
      height={figure.height}
      fetchPriority="high"
      alt={name}
      draggable={false}
      className="absolute top-0 max-w-none [image-rendering:pixelated]"
      style={{ width: pixels(figure.width), height: pixels(figure.height), left }}
    />
  );
}

function pixels(count: number): string {
  return `calc(${count} * var(--pixel))`;
}
