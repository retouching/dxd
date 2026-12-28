import { createContext, use } from "react";
import type { Place } from "@/router/place";
import type { Router } from "@/router/router";

export const RouterContext = createContext<Router | null>(null);
export const PlaceContext = createContext<Place | null>(null);

export function useRouter(): Router {
  const router = use(RouterContext);
  if (!router) {
    throw new Error("this component is outside of the router");
  }
  return router;
}

/** Where the page on the screen is. */
export function usePlace(): Place {
  const place = use(PlaceContext);
  if (!place) {
    throw new Error("this component is outside of the router");
  }
  return place;
}
