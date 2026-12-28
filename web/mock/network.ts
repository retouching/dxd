import type { MockAnswer } from "./answer";
import type { MockApi } from "./api";

export interface MockNetwork {
  fetch: (input: string, init?: RequestInit) => Promise<Response>;
  XMLHttpRequest: new () => EventTarget;
}

export interface NetworkOptions {
  /** Start of the addresses of the API. */
  address: string;
  /** Waits before each answer. By default, they come at once. */
  delay?: (path: string) => Promise<void>;
  /** Waits while bytes leave, and says how many left. By default, they leave in two halves at once. */
  sendBytes?: (request: {
    path: string;
    size: number;
    signal: AbortSignal;
  }) => AsyncIterable<number>;
}

async function* inTwoHalves({ size }: { size: number }): AsyncGenerator<number> {
  yield await Promise.resolve(Math.floor(size / 2));
  yield size;
}

function pathOf(address: string, url: string): string {
  if (!url.startsWith(`${address}/`)) {
    throw new Error(`${url} is not an address of the API`);
  }
  return url.slice(address.length);
}

function tokenOf(headers: Headers): string | undefined {
  return headers.get("Authorization")?.replace(/^Bearer /, "");
}

/** What the browser offers to send requests, connected to a MockApi. */
export function mockNetwork(
  api: MockApi,
  { address, delay = () => Promise.resolve(), sendBytes = inTwoHalves }: NetworkOptions,
): MockNetwork {
  return {
    fetch: async (url, init = {}) => {
      const path = pathOf(address, url);
      await delay(path);
      init.signal?.throwIfAborted();
      const headers = new Headers(init.headers);
      const json = headers.get("Content-Type") === "application/json";
      const {
        status,
        body,
        headers: extra,
      } = api.answer({
        method: init.method ?? "GET",
        path,
        token: tokenOf(headers),
        proof: headers.get("DPoP") ?? undefined,
        body: json && typeof init.body === "string" ? JSON.parse(init.body) : undefined,
      });
      return Response.json(body, { status, headers: { ...extra } });
    },

    XMLHttpRequest: class extends EventTarget {
      readonly upload = new EventTarget();
      status = 0;
      responseText = "";
      readonly #headers = new Headers();
      readonly #stopped = new AbortController();
      #answer: MockAnswer | undefined;
      #method = "";
      #path = "";

      open(method: string, url: string): void {
        this.#method = method;
        this.#path = pathOf(address, url);
      }

      setRequestHeader(name: string, value: string): void {
        this.#headers.set(name, value);
      }

      getResponseHeader(name: string): string | null {
        return this.#answer?.headers?.[name] ?? null;
      }

      abort(): void {
        this.#stopped.abort();
        this.dispatchEvent(new Event("abort"));
      }

      async send(bytes: Blob): Promise<void> {
        const { signal } = this.#stopped;
        const total = bytes.size;
        for await (const loaded of sendBytes({ path: this.#path, size: total, signal })) {
          if (signal.aborted) {
            return;
          }
          this.upload.dispatchEvent(new ProgressEvent("progress", { loaded, total }));
        }
        if (signal.aborted) {
          return;
        }
        try {
          this.#answer = api.answer({
            method: this.#method,
            path: this.#path,
            token: tokenOf(this.#headers),
            proof: undefined,
            body: total,
          });
        } catch {
          this.dispatchEvent(new Event("error"));
          return;
        }
        this.status = this.#answer.status;
        this.responseText = JSON.stringify(this.#answer.body);
        this.dispatchEvent(new Event("load"));
      }
    },
  };
}
