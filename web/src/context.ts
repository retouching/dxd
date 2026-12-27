import type { Api } from "@/api/api";

/** What every page can use. */
export interface SiteContext {
  api: Api;
}
