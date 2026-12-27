export interface MockAnswer {
  status: number;
  body: unknown;
  headers?: Readonly<Record<string, string>>;
}

export interface MockRequest {
  method: string;
  /** Without the address of the API. */
  path: string;
  token: string | undefined;
  /** The DPoP proof, for the requests that open or renew a session. */
  proof: string | undefined;
  /** The JSON of the request, or the size of a part. */
  body: unknown;
}

export function ok(data: unknown, status = 200): MockAnswer {
  return { status, body: { data } };
}

export function refuse(status: number, code: string, detail: string, data?: unknown): MockAnswer {
  return { status, body: { error: { code, detail, ...(data !== undefined && { data }) } } };
}

export function seconds(): number {
  return Math.round(Date.now() / 1000);
}

export function field(body: unknown, name: string): unknown {
  return Reflect.get(Object(body), name);
}
