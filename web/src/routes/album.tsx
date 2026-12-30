import type { VNode } from "preact";
import { PublicAlbum } from "@/components/album/PublicAlbum";
import { FigurePage } from "@/components/FigurePage";
import { WithSite } from "@/components/WithSite";
import { useListQuery } from "@/library/useListQuery";
import type { PageProps } from "@/router/routes";
import { useMascot } from "@/routes/useMascot";

export function Page({ api, place, id }: PageProps): VNode {
  const mascot = useMascot(place);
  const { query, onQuery } = useListQuery(`/album/${id}`);
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Album" size="list">
          {message}
        </FigurePage>
      )}
    >
      {({ config, account }, logOut) => (
        <PublicAlbum
          key={id}
          config={config}
          account={account}
          logOut={logOut}
          mascot={mascot}
          gallery={api.gallery}
          id={id}
          page={query.page}
          onPage={(page) => onQuery({ ...query, page })}
        />
      )}
    </WithSite>
  );
}
