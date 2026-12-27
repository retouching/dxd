import type { ListedFile } from "@/library/types";

const MEDIA: readonly ListedFile["category"][] = ["image", "video", "audio"];

/** Whether an album takes this file. */
export function isMedia({ category }: Pick<ListedFile, "category">): boolean {
  return MEDIA.includes(category);
}
