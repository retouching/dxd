import { SudoRequiredError } from "@/account/settings";
import { hasCode } from "@/api/errors";
import { Fields } from "@/api/fields";
import { request, requestAnswer, requestFields, requestList } from "@/api/request";
import type { WithSession } from "@/api/visitor";
import type { LoadList } from "@/library/types";

type Method = "POST" | "PUT" | "PATCH" | "DELETE";
type Body = Readonly<Record<string, unknown>>;

/** Requests of the account that is logged in. The ones that change something can reject with a SudoRequiredError. */
export interface AccountCalls {
  change: (method: Method, url: string, body?: Body) => Promise<void>;
  /** Deletes something. It also resolves when it is already gone. */
  remove: (url: string) => Promise<void>;
  /** Reads the object that the server answers to a change, or to a request that asks who is there. */
  ask: (method: Method | "GET", url: string, body?: Body) => Promise<Fields>;
  /** Changes something and reads the list that the server answers. */
  askAll: <Item>(
    method: Method,
    url: string,
    body: Body,
    read: (item: Fields) => Item,
  ) => Promise<readonly Item[]>;
  read: (url: string, signal: AbortSignal) => Promise<Fields>;
  /** Reads a list that has pages. `filter` adds parameters to its address. */
  pages: <Item>(
    url: string,
    read: (item: Fields) => Item,
    filter?: Readonly<Record<string, string>>,
  ) => LoadList<Item>;
  /** Counts the items of a list that has pages. */
  total: (
    url: string,
    filter?: Readonly<Record<string, string>>,
    signal?: AbortSignal,
  ) => Promise<number>;
  /** Reads a list that has no pages. */
  all: <Item>(
    url: string,
    read: (item: Fields) => Item,
    signal: AbortSignal,
  ) => Promise<readonly Item[]>;
}

async function behindSudo<T>(action: () => Promise<T>): Promise<T> {
  try {
    return await action();
  } catch (error) {
    throw hasCode(error, "sudo_required") ? new SudoRequiredError() : error;
  }
}

function itemsOf<Item>(answer: Fields, read: (item: Fields) => Item): readonly Item[] {
  return answer.list("data").map((item) => read(new Fields(item)));
}

export function accountCalls(withAccount: WithSession): AccountCalls {
  const change: AccountCalls["change"] = async (method, url, body) => {
    await behindSudo(() =>
      withAccount((token) => request(method, url, { token, ...(body && { body }) })),
    );
  };
  return {
    change,
    remove: async (url) => {
      try {
        await change("DELETE", url);
      } catch (error) {
        if (!hasCode(error, "not_found")) {
          throw error;
        }
      }
    },
    ask: (method, url, body) =>
      behindSudo(() =>
        withAccount((token) => requestFields(method, url, { token, ...(body && { body }) })),
      ),
    askAll: async (method, url, body, read) => {
      const answer = await behindSudo(() =>
        withAccount((token) => requestAnswer(method, url, { token, body })),
      );
      return itemsOf(answer, read);
    },
    read: (url, signal) => withAccount((token) => requestFields("GET", url, { token, signal })),
    pages:
      (url, read, filter = {}) =>
      (query, signal) =>
        withAccount((token) => requestList(url, { token, query, filter, signal, read })),
    total: async (url, filter, signal) => {
      const parameters = new URLSearchParams({ per_page: "1", ...filter });
      const answer = await withAccount((token) =>
        requestAnswer("GET", `${url}?${parameters}`, { token, ...(signal && { signal }) }),
      );
      return answer.object("meta").number("total");
    },
    all: async (url, read, signal) => {
      const answer = await withAccount((token) => requestAnswer("GET", url, { token, signal }));
      return itemsOf(answer, read);
    },
  };
}
