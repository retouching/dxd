import { createFileRoute, useLocation } from "@tanstack/react-router";
import { type ReactElement, useState } from "react";
import { PublicAlbum } from "@/components/album/PublicAlbum";
import { FigurePage } from "@/components/FigurePage";
import { WithSite } from "@/components/WithSite";
import { queryOf, readListSearch } from "@/library/search";
import { chooseMascot } from "@/mascots";

interface AlbumSearch {
  mascot?: string;
  page?: number;
}

export const Route = createFileRoute("/album")({
  validateSearch: ({ mascot, page }): AlbumSearch => ({
    ...(typeof mascot === "string" && { mascot }),
    ...readListSearch({ page }),
  }),
  component: AlbumRoute,
});

function AlbumRoute(): ReactElement {
  const { api } = Route.useRouteContext();
  const search = Route.useSearch();
  const navigate = Route.useNavigate();
  const [mascot] = useState(() => chooseMascot(search.mascot));
  const id = useLocation({ select: ({ hash }) => hash });
  return (
    <WithSite
      api={api}
      frame={(message) => (
        <FigurePage mascot={mascot} title="Album">
          {message}
        </FigurePage>
      )}
    >
      {({ config, account }) => (
        <PublicAlbum
          key={id}
          config={config}
          account={account}
          mascot={mascot}
          gallery={api.gallery}
          id={id}
          page={queryOf(search).page}
          onPage={(page) => navigate({ search: { ...search, page }, hash: true })}
        />
      )}
    </WithSite>
  );
}
