import { readQuery, searchOf } from "@/library/search";
import type { ListQuery } from "@/library/types";
import type { Address } from "@/router/addresses";
import { usePlace, useRouter } from "@/router/routerContext";

export interface ListControls {
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** What a list shows, which is in the address of its page. */
export function useListQuery(page: Address): ListControls {
  const { go } = useRouter();
  const query = readQuery(usePlace().search);
  return {
    query,
    onQuery: (next) => {
      const typing = next.search !== query.search;
      return go(page, { search: searchOf(next), replace: typing, still: typing });
    },
  };
}
