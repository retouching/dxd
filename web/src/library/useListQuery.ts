import { useNavigate } from "@tanstack/react-router";
import { type ListSearch, queryOf, searchOf } from "@/library/search";
import type { ListQuery } from "@/library/types";

/** The addresses that show a list. */
type ListAddress =
  | {
      to:
        | "/files"
        | "/albums"
        | "/admin/accounts"
        | "/admin/files"
        | "/admin/albums"
        | "/admin/invites"
        | "/admin/blocks";
    }
  | {
      to: "/admin/accounts/$account/files" | "/admin/accounts/$account/albums";
      params: { account: string };
    };

export interface ListControls {
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** What a list shows, which is in the address of its page. */
export function useListQuery(address: ListAddress, search: ListSearch): ListControls {
  const navigate = useNavigate();
  const query = queryOf(search);
  return {
    query,
    onQuery: (next) => {
      const typing = next.search !== query.search;
      return navigate({
        ...address,
        search: searchOf(next),
        replace: typing,
        resetScroll: !typing,
      });
    },
  };
}
