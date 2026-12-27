import { noAnswer, toApiError } from "@/api/errors";
import { Fields } from "@/api/fields";

interface Answer {
  ok: boolean;
  text: string;
  retryAfter: string | null;
}

/** The `data` of an answer. A proxy can answer in the place of the server, but never in JSON. */
function dataOf({ ok, text, retryAfter }: Answer): unknown {
  let answer: unknown;
  try {
    answer = JSON.parse(text);
  } catch {
    throw noAnswer();
  }
  if (!ok) {
    throw toApiError(answer, retryAfter);
  }
  return Reflect.get(Object(answer), "data");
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

/** Sends a request to the API and returns the `data` of its answer. */
export async function request(
  method: "GET" | "POST" | "DELETE",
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
  return dataOf(answer);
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
        dataOf({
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

/** Reads the `data` of an answer that is an object. */
export async function requestFields(...args: Parameters<typeof request>): Promise<Fields> {
  return new Fields(await request(...args));
}
