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
  /** Changes something and reads the object that the server answers. */
  ask: (method: Method, url: string, body?: Body) => Promise<Fields>;
  /** Changes something and reads the list that the server answers. */
  askAll: <Item>(
    method: Method,
    url: string,
    body: Body,
    read: (item: Fields) => Item,
  ) => Promise<readonly Item[]>;
  read: (url: string, signal: AbortSignal) => Promise<Fields>;
  /** Reads a list that has pages. */
  pages: <Item>(url: string, read: (item: Fields) => Item) => LoadList<Item>;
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
    pages: (url, read) => (query, signal) =>
      withAccount((token) => requestList(url, { token, query, signal, read })),
    all: async (url, read, signal) => {
      const answer = await withAccount((token) => requestAnswer("GET", url, { token, signal }));
      return itemsOf(answer, read);
    },
  };
}
