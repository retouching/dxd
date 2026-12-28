import { type ReactElement, type ReactNode, useCallback } from "react";
import type { Account } from "@/account/types";
import { AccountNotice } from "@/components/account/AccountNotice";
import { AlbumGrid } from "@/components/album/AlbumGrid";
import { AlbumPassword } from "@/components/album/AlbumPassword";
import { FigurePage } from "@/components/FigurePage";
import { Pager } from "@/components/panel/Pager";
import { SiteLinks } from "@/components/SiteLinks";
import { SmallButton } from "@/components/SmallButton";
import { AlbumLockedError, AlbumMissingError, type Gallery } from "@/library/types";
import { useLoad } from "@/library/useLoad";
import type { Mascot } from "@/mascots";
import { formatCount } from "@/upload/format";
import type { SiteConfig } from "@/upload/types";

const MISSING = {
  title: "This album does not exist",
  text: "Its link is incomplete, or somebody deleted the album.",
  next: "home",
} as const;

interface PublicAlbumProps {
  config: SiteConfig;
  account: Account | null;
  mascot: Mascot;
  gallery: Gallery;
  id: string;
  page: number;
  onPage: (page: number) => void;
}

/** The page of the link of an album. */
export function PublicAlbum({
  config,
  account,
  mascot,
  gallery,
  id,
  page,
  onPage,
}: PublicAlbumProps): ReactElement {
  const { state, reload } = useLoad(
    useCallback(
      (signal) => (id ? gallery.open(id, page, signal) : Promise.reject(new AlbumMissingError())),
      [gallery, id, page],
    ),
  );

  if (state.status === "ready") {
    const { album, files } = state.value;
    return (
      <FigurePage
        mascot={mascot}
        title={album.name}
        size="list"
        footer={<SiteLinks config={config} loggedIn={account !== null} />}
      >
        <p>{formatCount(files.total, "file")}</p>
        <div aria-busy={state.updating} className="mt-3 grid gap-4">
          {files.items.length === 0 ? (
            <p className="border-ink border-t-2 border-dotted py-6 text-center">
              {files.total === 0 ? "This album is empty." : "This page is empty."}
            </p>
          ) : (
            <AlbumGrid files={files.items} />
          )}
          {files.total > files.size && files.items.length > 0 && (
            <footer className="border-ink border-t-2 border-dotted pt-3">
              <Pager page={files} onPage={onPage} />
            </footer>
          )}
        </div>
      </FigurePage>
    );
  }
  if (state.status === "loading") {
    return <Message mascot={mascot}>{<p role="status">Loading…</p>}</Message>;
  }
  if (state.error instanceof AlbumMissingError) {
    return <AccountNotice notice={MISSING} mascot={mascot} />;
  }
  if (state.error instanceof AlbumLockedError) {
    return (
      <AlbumPassword
        mascot={mascot}
        unlock={async (password) => {
          await gallery.unlock(id, password);
          reload();
        }}
      />
    );
  }
  return (
    <Message mascot={mascot}>
      <p role="alert" className="text-alert font-bold">
        {state.reason}
      </p>
      <SmallButton main label="Try again" onClick={reload} />
    </Message>
  );
}

function Message({ mascot, children }: { mascot: Mascot; children: ReactNode }): ReactElement {
  return (
    <FigurePage mascot={mascot} title="Album">
      <div className="grid min-h-36 place-content-center justify-items-center gap-3 text-center">
        {children}
      </div>
    </FigurePage>
  );
}
