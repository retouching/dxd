import type { VNode } from "preact";
import { useEffect, useRef } from "preact/hooks";
import { RUNES } from "@/components/runes";

// Sizes of the ring in the pictures of the mascots, in their own pixels.
const SIZE = 159;
const CENTER = (SIZE - 1) / 2;
const OUTER = CENTER - 5.6;
const ROWS = 12;
const COLUMNS = 8;
const LENGTH = 2 * Math.PI * (OUTER - ROWS / 2);

const TURN = 2 * Math.PI;
const SPEED = TURN / 14; // per second
const FRAME = 1000 / 12;
const LONGEST_FRAME = 200; // the page can come back after a long time in the background

interface Spot {
  x: number;
  y: number;
  angle: number;
  row: number;
}

/** The pixels of the ring, in polar coordinates. */
const SPOTS: readonly Spot[] = Array.from({ length: SIZE * SIZE }, (_, index) => {
  const x = index % SIZE;
  const y = Math.floor(index / SIZE);
  return {
    x,
    y,
    angle: Math.atan2(x - CENTER, CENTER - y),
    row: Math.floor(OUTER - Math.hypot(x - CENTER, y - CENTER)),
  };
}).filter(({ row }) => row >= 0 && row < ROWS);

function draw(canvas: HTMLCanvasElement, text: string, turn: number): void {
  const context = canvas.getContext("2d");
  if (!context) {
    return;
  }
  context.clearRect(0, 0, SIZE, SIZE);
  context.fillStyle = getComputedStyle(canvas).color;
  const runes = Array.from(text, (rune) => RUNES[rune] ?? "");
  const width = LENGTH / runes.length;
  for (const { x, y, angle, row } of SPOTS) {
    const place = ((((angle - turn) / TURN) % 1) + 1) % 1;
    const position = place * runes.length;
    const index = Math.floor(position);
    const column = Math.floor((position - index) * width - (width - COLUMNS) / 2);
    const bits = Number.parseInt(runes[index]?.slice(2 * row, 2 * row + 2) || "0", 16);
    if (column >= 0 && column < COLUMNS && (bits >> (COLUMNS - 1 - column)) & 1) {
      context.fillRect(x, y, 1, 1);
    }
  }
}

interface Motion {
  /** Angle of the text, in radians. */
  turn: number;
  /** In radians per second. */
  speed: number;
}

/** The motion after some seconds. The speed changes little by little, and reaches 0 when the ring stops. */
function advance({ turn, speed }: Motion, turning: boolean, seconds: number): Motion {
  const next = speed + ((turning ? SPEED : 0) - speed) * Math.min(1, seconds * 5);
  return {
    turn: (turn + next * seconds) % TURN,
    speed: !turning && next < SPEED / 20 ? 0 : next,
  };
}

interface RuneRingProps {
  text: string;
  turning: boolean;
}

/** Text written around the medallion. It turns while `turning`, unless the person asked for less motion. */
export function RuneRing({ text, turning }: RuneRingProps): VNode {
  const canvas = useRef<HTMLCanvasElement>(null);
  const motion = useRef<Motion>({ turn: 0, speed: 0 });

  useEffect(() => {
    const element = canvas.current;
    if (!element) {
      return;
    }
    draw(element, text, motion.current.turn);
    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (still || (!turning && motion.current.speed === 0)) {
      return;
    }

    let last = performance.now();
    let request = requestAnimationFrame(function step(now) {
      if (now - last >= FRAME) {
        const seconds = Math.min(now - last, LONGEST_FRAME) / 1000;
        last = now;
        motion.current = advance(motion.current, turning, seconds);
        draw(element, text, motion.current.turn);
      }
      if (turning || motion.current.speed > 0) {
        request = requestAnimationFrame(step);
      }
    });
    return () => cancelAnimationFrame(request);
  }, [text, turning]);

  return (
    <canvas
      ref={canvas}
      width={SIZE}
      height={SIZE}
      className="text-on-accent absolute inset-0 size-full [image-rendering:pixelated]"
    />
  );
}
