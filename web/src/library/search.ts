import type { ListQuery } from "@/library/types";

/** Reads what a list shows from the search of its address. */
export function readQuery(search: string): ListQuery {
  const words = new URLSearchParams(search);
  const page = Number(words.get("page"));
  return {
    page: Number.isSafeInteger(page) && page > 1 ? page : 1,
    search: (words.get("q") ?? "").trim().slice(0, 100),
  };
}

export function searchOf({ page, search }: ListQuery): Record<string, string | number> {
  return { ...(page > 1 && { page }), ...(search && { q: search }) };
}
