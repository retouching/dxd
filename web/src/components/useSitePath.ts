import { useRouter } from "@tanstack/react-router";

/** Gives the path of a page. The site can be in a folder of its domain. */
export function useSitePath(): (page: string) => string {
  const { basepath } = useRouter();
  const folder = basepath.replace(/\/$/, "");
  return (page) => `${folder}${page}`;
}
