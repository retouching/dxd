import { useRouter } from "@/router/routerContext";

/** Gives the path of a page. The site can be in a folder of its domain. */
export function useSitePath(): (page: string) => string {
  return useRouter().hrefOf;
}
