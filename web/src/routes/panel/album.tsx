import type { ReactElement } from "react";
import { AlbumPage } from "@/components/panel/albums/AlbumPage";
import { ALBUM_ACTIONS, readWindow } from "@/components/panel/window/actions";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";

export function Page({ api, id, rest }: PageProps): ReactElement {
  const { query, onQuery } = useListQuery(`/albums/${id}`);
  return (
    <AlbumPage
      key={id}
      library={api.library}
      id={id}
      window={readWindow(ALBUM_ACTIONS, rest)}
      page={query.page}
      onPage={(page) => onQuery({ ...query, page })}
    />
  );
}
