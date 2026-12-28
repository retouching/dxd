import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { Icon } from "@/components/Icon";
import type { IconName } from "@/components/icons";
import type { ListedFile } from "@/library/types";

const ICONS: Readonly<Record<ListedFile["category"], IconName>> = {
  image: "image",
  video: "play",
  audio: "sound",
  document: "text",
  other: "box",
};

interface ThumbnailProps {
  file: ListedFile;
  /** Fills the width of its place instead of 36 pixels, and has a mark in its corner. */
  large?: boolean;
}

/** The small image of a file, or an icon for its kind. */
export function Thumbnail({ file, large = false }: ThumbnailProps): VNode {
  const { category, thumbnail_url: url } = file;
  const [broken, setBroken] = useState<string>();
  const image = url && url !== broken ? url : undefined;
  const mark = markOf(file, image !== undefined);
  return (
    <span
      className={`border-ink bg-tile text-accent-ink relative grid shrink-0 place-items-center overflow-hidden border-2 ${large ? "aspect-square w-full" : "size-9"}`}
    >
      {image ? (
        <img
          src={image}
          alt=""
          loading="lazy"
          onError={() => setBroken(image)}
          className="size-full object-cover"
        />
      ) : (
        <Icon name={ICONS[category]} scale={large ? 4 : 2} />
      )}
      {large && mark && (
        <span className="border-ink bg-paper text-ink absolute right-0 bottom-0 border-t-2 border-l-2 p-1.5">
          <Icon name={mark} />
        </span>
      )}
    </span>
  );
}

/** What the corner says about a file. The image of a video looks like the one of a photo. */
function markOf({ category, visibility }: ListedFile, hasImage: boolean): IconName | undefined {
  if (visibility === "private") {
    return "lock";
  }
  return hasImage && category === "video" ? "play" : undefined;
}
