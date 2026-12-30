import type { VNode } from "preact";
import { useCallback } from "preact/hooks";
import type { Account } from "@/account/types";
import { AccountNotice } from "@/components/account/AccountNotice";
import { AlbumGrid } from "@/components/album/AlbumGrid";
import { AlbumPassword } from "@/components/album/AlbumPassword";
import { FigurePage } from "@/components/FigurePage";
import { PageMessage } from "@/components/PageMessage";
import { Pager } from "@/components/panel/Pager";
import { SiteLinks } from "@/components/SiteLinks";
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
  /** Closes the session and shows the page without the account. */
  logOut: () => Promise<void>;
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
  logOut,
  mascot,
  gallery,
  id,
  page,
  onPage,
}: PublicAlbumProps): VNode {
  const { state, reload } = useLoad(
    useCallback(
      (signal) => (id ? gallery.open(id, page, signal) : Promise.reject(new AlbumMissingError())),
      [gallery, id, page],
    ),
  );

  const links = <SiteLinks config={config} loggedIn={account !== null} logOut={logOut} />;
  if (state.status === "ready") {
    const { album, files } = state.value;
    return (
      <FigurePage
        mascot={mascot}
        title={album.name}
        size="list"
        foot={
          files.total > files.size &&
          files.items.length > 0 && <Pager page={files} onPage={onPage} />
        }
        footer={links}
      >
        <p>{formatCount(files.total, "file")}</p>
        <div aria-busy={state.updating} className="mt-3">
          {files.items.length === 0 ? (
            <p className="border-ink border-t-2 border-dotted py-6 text-center">
              {files.total === 0 ? "This album is empty." : "This page is empty."}
            </p>
          ) : (
            <AlbumGrid files={files.items} />
          )}
        </div>
      </FigurePage>
    );
  }
  if (state.status === "failed" && state.error instanceof AlbumMissingError) {
    return <AccountNotice notice={MISSING} mascot={mascot} />;
  }
  if (state.status === "failed" && state.error instanceof AlbumLockedError) {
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
    <FigurePage mascot={mascot} title="Album" size="list" footer={links}>
      <PageMessage reason={state.status === "failed" ? state.reason : undefined} onRetry={reload} />
    </FigurePage>
  );
}
