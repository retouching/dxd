import type { ComponentChildren, ComponentType } from "preact";
import type { Api, Site } from "@/api/api";
import type { PageName, TextPage } from "@/pages/types";
import type { Path } from "@/router/addresses";
import type { Place } from "@/router/place";

/** What every page receives. */
export interface PageProps {
  api: Api;
  place: Place;
  /** What the address has in the place of `:id`, or nothing. */
  id: string;
  /** The end of the address, which names a window. */
  rest: readonly string[];
  /** The text that the router asked for before the page. */
  text: TextPage | undefined;
}

export interface PageModule {
  Page: ComponentType<PageProps>;
  /** Takes its place when what it needs is late. */
  Waits?: ComponentType<PageProps>;
}

export interface PanelProps {
  api: Api;
  place: Place;
  /** What the router asked for before the panel. */
  site: Site | undefined;
  children: ComponentChildren;
}

export interface PanelModule {
  Panel: ComponentType<PanelProps>;
  Waits: ComponentType<Pick<PanelProps, "place">>;
}

export interface Route {
  load: () => Promise<PageModule>;
  /** It is inside the panel. */
  panel?: true;
  /** The text to ask for before the page. */
  text?: PageName;
}

const ACCOUNT: Route = { panel: true, load: () => import("@/routes/panel/siteAccount") }; // its tabs keep it on the screen

/** The code of each page, which loads when somebody opens it. */
export const ROUTES: Readonly<Record<Path, Route>> = {
  "/": { load: () => import("@/routes/home") },
  "/login": { load: () => import("@/routes/login") },
  "/register": { load: () => import("@/routes/register") },
  "/reset": { load: () => import("@/routes/reset") },
  "/delete": { load: () => import("@/routes/delete") },
  "/album/:id": { load: () => import("@/routes/album") },
  "/faq": { text: "faq", load: () => import("@/routes/text") },
  "/privacy": { text: "privacy", load: () => import("@/routes/text") },
  "/terms": { text: "terms", load: () => import("@/routes/text") },
  "/upload-api": { load: () => import("@/routes/uploadApi") },
  "/files": { panel: true, load: () => import("@/routes/panel/files") },
  "/albums": { panel: true, load: () => import("@/routes/panel/albums") },
  "/albums/:id": { panel: true, load: () => import("@/routes/panel/album") },
  "/account": { panel: true, load: () => import("@/routes/panel/account") },
  "/account/passkeys": { panel: true, load: () => import("@/routes/panel/passkeys") },
  "/admin": { panel: true, load: () => import("@/routes/panel/overview") },
  "/admin/files": { panel: true, load: () => import("@/routes/panel/siteFiles") },
  "/admin/albums": { panel: true, load: () => import("@/routes/panel/siteAlbums") },
  "/admin/accounts": { panel: true, load: () => import("@/routes/panel/siteAccounts") },
  "/admin/accounts/:id": ACCOUNT,
  "/admin/accounts/:id/files": ACCOUNT,
  "/admin/accounts/:id/albums": ACCOUNT,
  "/admin/invites": { panel: true, load: () => import("@/routes/panel/invites") },
  "/admin/blocks": { panel: true, load: () => import("@/routes/panel/blocks") },
  "/admin/storages": { panel: true, load: () => import("@/routes/panel/storages") },
  "/admin/pages": { panel: true, load: () => import("@/routes/panel/sitePages") },
  "/admin/pages/:id": { panel: true, load: () => import("@/routes/panel/sitePage") },
  "/admin/settings": { panel: true, load: () => import("@/routes/panel/siteSettings") },
};

/** The page of an address that has none. */
export const MISSING: Route = { load: () => import("@/routes/missing") };

/** The frame of every page of the panel. */
export const loadPanel = (): Promise<PanelModule> => import("@/routes/panel/frame");
