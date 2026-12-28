import { useEffect, useState } from "preact/hooks";

const LETTER = 28; // milliseconds

interface Typed {
  /** How many letters are written. */
  count: number;
  finish: () => void;
}

/** Writes a text letter by letter, or at once when the person asked for less motion. */
export function useTyped(text: string): Typed {
  const [typed, setTyped] = useState({ text, count: 0 });
  const count = typed.text === text ? typed.count : 0;
  const finished = count >= text.length;

  useEffect(() => {
    if (finished) {
      return;
    }
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      setTyped({ text, count: text.length });
      return;
    }
    const timer = setInterval(() => {
      setTyped((last) => ({ text, count: last.text === text ? last.count + 1 : 1 }));
    }, LETTER);
    return () => clearInterval(timer);
  }, [text, finished]);

  return { count, finish: () => setTyped({ text, count: text.length }) };
}
