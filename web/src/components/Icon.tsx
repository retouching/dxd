import type { ReactElement } from "react";
import { type IconName, outline } from "@/components/icons";

interface IconProps {
  name: IconName;
  /** Screen pixels for each pixel of the drawing. */
  scale?: 1 | 2 | 4;
}

/** A small drawing next to a text, or in a button that has a name. */
export function Icon({ name, scale = 1 }: IconProps): ReactElement {
  return (
    <svg
      aria-hidden="true"
      width={12 * scale}
      height={12 * scale}
      viewBox="0 0 12 12"
      shapeRendering="crispEdges"
      className="shrink-0 fill-current"
    >
      <path d={outline(name)} />
    </svg>
  );
}
