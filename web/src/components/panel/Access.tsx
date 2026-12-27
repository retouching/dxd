import type { ReactElement } from "react";
import { Icon } from "@/components/Icon";
import type { Visibility } from "@/upload/types";

/** Who can open a file or an album. */
export function Access({ visibility }: { visibility: Visibility }): ReactElement {
  return visibility === "private" ? (
    <span className="flex items-center gap-1.5">
      <Icon name="lock" />
      Private
    </span>
  ) : (
    <span>Public</span>
  );
}
