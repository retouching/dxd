import type { WindowControls } from "@/components/lost/Window";
import type { Mascot } from "@/mascots";

export interface SceneProps {
  mascot: Mascot;
  onMascot: (mascot: Mascot) => void;
  controls: WindowControls;
}

export const SCENES = ["novel", "puzzle", "trail"] as const;

export type SceneName = (typeof SCENES)[number];

/** The scene with this name, or a random one. */
export function chooseScene(name?: string): SceneName {
  return (
    SCENES.find((scene) => scene === name) ??
    SCENES[Math.floor(Math.random() * SCENES.length)] ??
    "novel"
  );
}

export function nextScene(scene: SceneName): SceneName {
  return SCENES[(SCENES.indexOf(scene) + 1) % SCENES.length] ?? "novel";
}
