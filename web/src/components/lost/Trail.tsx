import type { TargetedPointerEvent, VNode } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import { HomeLink } from "@/components/lost/HomeLink";
import { OtherButton } from "@/components/lost/OtherButton";
import { Stage } from "@/components/lost/Stage";
import type { SceneProps } from "@/components/lost/scenes";
import { TITLE } from "@/components/lost/title";
import { Window } from "@/components/lost/Window";

interface Point {
  x: number;
  y: number;
}

const STEP = { x: 24, y: 14 }; // between two copies, in CSS pixels
const ENTRANCE = 9;
const LONGEST = 60;
const HEIGHT = 140; // of the stage, in pixels of the pictures

const ARROWS: Readonly<Record<string, Point>> = {
  ArrowUp: { x: 0, y: -STEP.x },
  ArrowDown: { x: 0, y: STEP.x },
  ArrowLeft: { x: -STEP.x, y: 0 },
  ArrowRight: { x: STEP.x, y: 0 },
};

/** Where the window was before it reached the middle of the page. */
const START: readonly Point[] = Array.from({ length: ENTRANCE }, (_, index) => ({
  x: (index - ENTRANCE) * STEP.x,
  y: (index - ENTRANCE) * STEP.y,
}));

/** A window that leaves copies of itself behind, like on a computer that does not answer. */
export function Trail({ mascot, controls }: SceneProps): VNode {
  const [entrance, setEntrance] = useState(0);
  const [trail, setTrail] = useState(START);
  const [place, setPlace] = useState<Point>({ x: 0, y: 0 });
  const grip = useRef<Point>(undefined);

  useEffect(() => {
    if (entrance >= ENTRANCE) {
      return;
    }
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    const timer = setTimeout(() => setEntrance(still ? ENTRANCE : entrance + 1), still ? 0 : 45);
    return () => clearTimeout(timer);
  }, [entrance]);

  function moveTo({ x, y }: Point): void {
    const next = {
      x: limit(x, window.innerWidth / 2),
      y: limit(y, window.innerHeight / 2),
    };
    const last = trail.at(-1);
    if (!last || Math.hypot(place.x - last.x, place.y - last.y) >= STEP.x) {
      setTrail([...trail, place].slice(-LONGEST));
    }
    setPlace(next);
  }

  function hold(event: TargetedPointerEvent<HTMLButtonElement>): void {
    event.currentTarget.setPointerCapture(event.pointerId);
    grip.current = { x: event.clientX - place.x, y: event.clientY - place.y };
  }

  function drag(event: PointerEvent): void {
    if (grip.current) {
      moveTo({ x: event.clientX - grip.current.x, y: event.clientY - grip.current.y });
    }
  }

  function moveWithKey(event: KeyboardEvent): void {
    const step = ARROWS[event.key];
    if (step) {
      event.preventDefault();
      moveTo({ x: place.x + step.x, y: place.y + step.y });
    }
  }

  function clean(): void {
    setTrail([]);
    setPlace({ x: 0, y: 0 });
  }

  const copies = trail === START ? START.slice(0, entrance) : trail;
  const shown = trail === START ? (START[entrance] ?? place) : place;
  return (
    <div
      className="relative w-full max-w-[468px] min-[1000px]:left-24"
      style={{ marginTop: `${ENTRANCE * STEP.y}px` }} // the first copies are below the name of the site
    >
      <div aria-hidden="true">
        {copies.map((copy) => (
          <div
            key={`${copy.x} ${copy.y}`}
            className="border-ink bg-paper absolute inset-0 border-2"
            style={{ transform: `translate(${copy.x}px, ${copy.y}px)` }}
          >
            <p className="bg-accent-ink text-paper border-ink flex min-h-9.5 items-center border-b-2 pl-3 font-bold pointer-coarse:min-h-12.5">
              {TITLE}
            </p>
            <Stage mascot={mascot} height={HEIGHT} left={-14} />
          </div>
        ))}
      </div>
      <div className="relative" style={{ transform: `translate(${shown.x}px, ${shown.y}px)` }}>
        <Window
          {...controls}
          className=""
          handle={
            <button
              type="button"
              aria-label="Move this window with the arrow keys"
              onPointerDown={hold}
              onPointerMove={drag}
              onPointerUp={() => {
                grip.current = undefined;
              }}
              onKeyDown={moveWithKey}
              className="focus-visible:outline-paper absolute inset-0 cursor-move touch-none focus-visible:shadow-none focus-visible:-outline-offset-4"
            />
          }
        >
          <Stage mascot={mascot} height={HEIGHT} left={-14} />
          <div className="border-ink grid gap-3 border-t-2 p-4">
            <p className="pixel-16">Drag this window by its title to draw with it.</p>
            <div className="grid gap-2 min-[500px]:grid-cols-2">
              <HomeLink />
              <OtherButton label="Clean the screen" onClick={clean} />
            </div>
          </div>
        </Window>
      </div>
    </div>
  );
}

function limit(value: number, most: number): number {
  return Math.min(most, Math.max(-most, Math.round(value)));
}
