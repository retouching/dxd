import { Link } from "@tanstack/react-router";
import { type ReactElement, useEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { Novel } from "@/components/lost/Novel";
import { Puzzle } from "@/components/lost/Puzzle";
import { chooseScene, nextScene } from "@/components/lost/scenes";
import { Trail } from "@/components/lost/Trail";
import { chooseMascot, type Mascot, nextMascot } from "@/mascots";

const VIEWS = { novel: Novel, puzzle: Puzzle, trail: Trail } as const;

interface NotFoundProps {
  /** Each of them is random without a value. */
  scene?: string | undefined;
  mascot?: string | undefined;
}

/** The page of an address that does not exist. Each visit shows one of its scenes, with one mascot. */
export function NotFound({ scene: name, mascot: key }: NotFoundProps): ReactElement {
  const [scene, setScene] = useState(() => chooseScene(name));
  const [mascot, setMascot] = useState(() => chooseMascot(key));
  const closeButton = useRef<HTMLButtonElement>(null);
  const View = VIEWS[scene];

  useEffect(() => {
    new Image().src = nextMascot(mascot).figure.picture; // so the next one comes at once
  }, [mascot]);

  /** The next pages keep this mascot. */
  function show({ key: next }: Mascot): void {
    setMascot(chooseMascot(next));
  }

  function close(): void {
    flushSync(() => {
      setScene(nextScene(scene));
      show(nextMascot(mascot));
    });
    closeButton.current?.focus();
  }

  return (
    <div data-mascot={mascot.key} className="art">
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <main className="grid min-h-svh grid-cols-1 content-center justify-items-center overflow-clip px-4 pt-4 pb-7">
        <Link to="/" translate="no" className="site-title relative z-10 mb-4 text-[5.375rem]">
          dxd.moe
        </Link>
        <View mascot={mascot} onMascot={show} controls={{ onClose: close, closeButton }} />
      </main>
    </div>
  );
}
