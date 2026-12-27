import { type ReactElement, useState } from "react";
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
  /** Fills the width of its place instead of 36 pixels. */
  large?: boolean;
}

/** The small image of a file, or an icon for its kind. */
export function Thumbnail({ file, large = false }: ThumbnailProps): ReactElement {
  const { category, thumbnail_url: url } = file;
  const [broken, setBroken] = useState<string>();
  return (
    <span
      className={`border-ink bg-tile text-accent-ink relative grid shrink-0 place-items-center overflow-hidden border-2 ${large ? "aspect-square w-full" : "size-9"}`}
    >
      {url && url !== broken ? (
        <>
          <img
            src={url}
            alt=""
            loading="lazy"
            onError={() => setBroken(url)}
            className="size-full object-cover"
          />
          {large && category === "video" && (
            <span className="border-ink bg-paper text-ink absolute right-0 bottom-0 border-t-2 border-l-2 p-1.5">
              <Icon name="play" />
            </span>
          )}
        </>
      ) : (
        <Icon name={ICONS[category]} scale={large ? 4 : 2} />
      )}
    </span>
  );
}
