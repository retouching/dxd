import type { ListQuery } from "@/library/types";

/** The part of an address that chooses what a list shows. */
export interface ListSearch {
  page?: number;
  q?: string;
}

export function readListSearch({ page, q }: Readonly<Record<string, unknown>>): ListSearch {
  const words = typeof q === "string" || typeof q === "number" ? String(q).trim() : "";
  return {
    ...(typeof page === "number" && Number.isSafeInteger(page) && page > 1 && { page }),
    ...(words && { q: words.slice(0, 100) }),
  };
}

export function queryOf({ page = 1, q = "" }: ListSearch): ListQuery {
  return { page, search: q };
}

export function searchOf({ page, search }: ListQuery): ListSearch {
  return { ...(page > 1 && { page }), ...(search && { q: search }) };
}
