import { useState } from "preact/hooks";
import { chooseMascot, type Mascot } from "@/mascots";
import type { Place } from "@/router/place";

/** The mascot that the address asks for, or another one. It stays as long as the page. */
export function useMascot({ search }: Place): Mascot {
  const [mascot] = useState(() =>
    chooseMascot(new URLSearchParams(search).get("mascot") ?? undefined),
  );
  return mascot;
}
