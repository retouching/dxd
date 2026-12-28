import type { VNode } from "preact";
import { Albums } from "@/components/panel/albums/Albums";
import { ALBUMS_ACTIONS, readWindow } from "@/components/panel/window/actions";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): VNode {
  return (
    <Albums
      library={api.library}
      opened={readWindow(ALBUMS_ACTIONS, rest)}
      {...useListQuery("/albums")}
    />
  );
}
