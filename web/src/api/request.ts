import { noAnswer, toApiError } from "@/api/errors";
import { Fields } from "@/api/fields";
import type { ListQuery, Page } from "@/library/types";

interface Answer {
  ok: boolean;
  text: string;
  retryAfter: string | null;
}

/** The JSON of an answer. A proxy can answer in the place of the server, but never in JSON. */
function contentOf({ ok, text, retryAfter }: Answer): unknown {
  let answer: unknown;
  try {
    answer = JSON.parse(text);
  } catch {
    throw noAnswer();
  }
  if (!ok) {
    throw toApiError(answer, retryAfter);
  }
  return answer;
}

interface RequestOptions {
  token?: string;
  body?: Readonly<Record<string, unknown>>;
  /** A DPoP proof, for the requests that open or renew a session. */
  proof?: string;
  signal?: AbortSignal;
  /** Lets the request end after the page closes. */
  keepalive?: boolean;
}

/** Sends a request to the API and returns its whole answer. */
async function ask(
  method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE",
  url: string,
  { token, body, proof, signal, keepalive = false }: RequestOptions = {},
): Promise<unknown> {
  const headers = new Headers();
  if (token !== undefined) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  if (body) {
    headers.set("Content-Type", "application/json");
  }
  if (proof !== undefined) {
    headers.set("DPoP", proof);
  }
  let answer: Answer;
  try {
    const response = await fetch(url, {
      method,
      headers,
      body: body ? JSON.stringify(body) : null,
      signal: signal ?? null,
      keepalive,
    });
    answer = {
      ok: response.ok,
      text: await response.text(),
      retryAfter: response.headers.get("Retry-After"),
    };
  } catch {
    signal?.throwIfAborted();
    throw noAnswer();
  }
  return contentOf(answer);
}

/** Sends a request to the API and returns the `data` of its answer. */
export async function request(...args: Parameters<typeof ask>): Promise<unknown> {
  return Reflect.get(Object(await ask(...args)), "data");
}

/** Reads the `data` of an answer that is an object. */
export async function requestFields(...args: Parameters<typeof ask>): Promise<Fields> {
  return new Fields(await request(...args));
}

interface ListOptions<Item> {
  token?: string;
  query: ListQuery;
  /** Other parameters of the list. */
  filter?: Readonly<Record<string, string>>;
  signal: AbortSignal;
  read: (item: Fields) => Item;
}

/** Asks for one page of a list. */
export async function requestList<Item>(
  url: string,
  { token, query, filter, signal, read }: ListOptions<Item>,
): Promise<Page<Item>> {
  const parameters = new URLSearchParams({
    page: String(query.page),
    ...(query.search && { q: query.search }),
    ...filter,
  });
  const options = { ...(token !== undefined && { token }), signal };
  const answer = new Fields(await ask("GET", `${url}?${parameters}`, options));
  return readPage(answer, answer.list("data"), read);
}

/** Reads the items of a page. The numbers of the page are next to the data of the answer. */
export function readPage<Item>(
  answer: Fields,
  items: readonly unknown[],
  read: (item: Fields) => Item,
): Page<Item> {
  const meta = answer.object("meta");
  return {
    items: items.map((item) => read(new Fields(item))),
    number: meta.number("page"),
    size: meta.number("per_page"),
    total: meta.number("total"),
  };
}

/** Sends a request to the API and reads its whole answer, for what is next to the data. */
export async function requestAnswer(...args: Parameters<typeof ask>): Promise<Fields> {
  return new Fields(await ask(...args));
}

interface BytesOptions {
  token: string;
  bytes: Blob;
  progress: (sent: number) => void;
  signal: AbortSignal;
}

/** Sends bytes and tells how many left, which `fetch` cannot do. */
export function sendBytes(
  url: string,
  { token, bytes, progress, signal }: BytesOptions,
): Promise<void> {
  const call = new XMLHttpRequest();
  const stop = (): void => call.abort();
  return new Promise<void>((resolve, reject) => {
    signal.throwIfAborted();
    signal.addEventListener("abort", stop);
    call.upload.addEventListener("progress", ({ loaded }) => progress(loaded));
    call.addEventListener("abort", () => reject(signal.reason));
    call.addEventListener("error", () => reject(noAnswer()));
    call.addEventListener("load", () => {
      try {
        contentOf({
          ok: call.status >= 200 && call.status < 300,
          text: call.responseText,
          retryAfter: call.getResponseHeader("Retry-After"),
        });
        resolve();
      } catch (error) {
        reject(error);
      }
    });
    call.open("PUT", url);
    call.setRequestHeader("Authorization", `Bearer ${token}`);
    call.send(bytes);
  }).finally(() => signal.removeEventListener("abort", stop));
}
