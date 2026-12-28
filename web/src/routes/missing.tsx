import type { VNode } from "preact";
import { NotFound } from "@/components/NotFound";
import type { PageProps } from "@/router/routes";

/** The page of an address that does not exist. */
export function Page({ place }: PageProps): VNode {
  const search = new URLSearchParams(place.search);
  return (
    <NotFound scene={search.get("scene") ?? undefined} mascot={search.get("mascot") ?? undefined} />
  );
}
