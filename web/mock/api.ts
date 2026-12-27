import type { SiteConfig, Visibility } from "@/upload/types";
import { mockConfig } from "./config";

// Answers like the API of docs/api.md, for the routes that the site calls. Nothing leaves the page.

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
  /** The JSON of the request, or the size of a part. */
  body: unknown;
}

interface MockUpload {
  name: string;
  size: number;
  visibility: Visibility;
  duration: number;
  token: string;
  partCount: number;
  received: Set<number>;
}

export interface MockOptions {
  config?: SiteConfig;
  partSize?: number;
  parallelParts?: number;
  /** Deletion codes that work from the start. */
  codes?: readonly string[];
}

const BLOCKED = /\.(exe|msi|bat|cmd|ps1|scr|jar)$/i;
const FIELDS = ["name", "size", "visibility", "duration", "password", "remove_metadata"];

function ok(data: unknown, status = 200): MockAnswer {
  return { status, body: { data } };
}

export function refuse(status: number, code: string, detail: string, data?: unknown): MockAnswer {
  return { status, body: { error: { code, detail, ...(data !== undefined && { data }) } } };
}

export class MockApi {
  /** Every request, the first one first. */
  readonly requests: MockRequest[] = [];
  readonly #config: SiteConfig;
  readonly #partSize: number;
  readonly #parallelParts: number;
  readonly #sessions = new Set<string>();
  readonly #uploads = new Map<string, MockUpload>();
  readonly #codes: Set<string>;
  readonly #failures: { request: RegExp; answer: MockAnswer | "no answer" }[] = [];
  #allowed = 0;
  #count = 0;

  constructor({
    config = mockConfig(),
    partSize = 16_777_216,
    parallelParts = 4,
    codes = [],
  }: MockOptions) {
    this.#codes = new Set(codes);
    this.#config = config;
    this.#partSize = partSize;
    this.#parallelParts = parallelParts;
  }

  /** Gives this answer to the next request that looks like "POST /v1/uploads". Without an answer, the connection fails. */
  failNext(request: RegExp, answer: MockAnswer | "no answer" = "no answer"): void {
    this.#failures.push({ request, answer });
  }

  /** Ends every anonymous session, as time does. */
  expireSessions(): void {
    this.#sessions.clear();
  }

  /** The upload with this ID, while it is not over. */
  upload(id: string): MockUpload | undefined {
    return this.#uploads.get(id);
  }

  /** Answers a request, or throws when the server cannot be reached. */
  answer(request: MockRequest): MockAnswer {
    this.requests.push(request);
    const line = `${request.method} ${request.path}`;
    const index = this.#failures.findIndex((planned) => planned.request.test(line));
    const [failure] = index === -1 ? [] : this.#failures.splice(index, 1);
    if (failure?.answer === "no answer") {
      throw new TypeError("Failed to fetch");
    }
    return failure?.answer ?? this.#route(line, request);
  }

  #route(line: string, request: MockRequest): MockAnswer {
    switch (line) {
      case "GET /v1/config":
        return ok({ ...this.#config, upload: { part_size: this.#partSize, parallel_parts: 4 } });
      case "POST /v1/auth/anonymous": {
        const token = this.#next("session");
        this.#sessions.add(token);
        return ok({ access_token: token, access_expires_at: seconds() + 300 }, 201);
      }
      case "POST /v1/auth/captcha":
        return this.#inSession(request, () => this.#solve(request.body));
      case "POST /v1/uploads":
        return this.#inSession(request, () => this.#start(request.body));
      case "POST /v1/deletions":
        return this.#codes.delete(String(field(request.body, "code")))
          ? ok(null)
          : refuse(404, "link_invalid", "This link is invalid or expired");
      default:
        return this.#uploadRoute(request);
    }
  }

  #inSession({ token }: MockRequest, action: () => MockAnswer): MockAnswer {
    return token !== undefined && this.#sessions.has(token)
      ? action()
      : refuse(401, "unauthenticated", "Invalid session");
  }

  #solve(body: unknown): MockAnswer {
    if (!this.#config.captcha) {
      return refuse(404, "not_found", "Captcha not found");
    }
    if (field(body, "captcha") === "wrong") {
      return refuse(403, "captcha_refused", "Solve a new captcha");
    }
    this.#allowed = this.#config.captcha.uploads;
    return ok(null);
  }

  #start(body: unknown): MockAnswer {
    const unknown = Object.keys(Object(body)).filter((key) => !FIELDS.includes(key));
    const [name, size, duration] = ["name", "size", "duration"].map((key) => field(body, key));
    const visibility = field(body, "visibility") === "private" ? "private" : "public";
    if (
      unknown.length > 0 ||
      typeof name !== "string" ||
      typeof size !== "number" ||
      typeof duration !== "number" ||
      (visibility === "private") !== (field(body, "password") !== undefined)
    ) {
      return refuse(422, "validation_failed", "Invalid request", { errors: [] });
    }
    const limit = this.#config.limits.anonymous.max_size;
    if (limit !== null && size > limit) {
      return refuse(413, "file_too_large", "The file is too large", { limit });
    }
    if (this.#config.captcha && this.#allowed === 0) {
      return refuse(403, "captcha_required", "Solve the captcha first");
    }
    this.#allowed -= 1;
    const id = this.#next("upload");
    const upload: MockUpload = {
      name,
      size,
      visibility,
      duration,
      token: `token of ${id}`,
      partCount: Math.max(1, Math.ceil(size / this.#partSize)),
      received: new Set(),
    };
    this.#uploads.set(id, upload);
    return ok(
      {
        id,
        upload_token: upload.token,
        part_size: this.#partSize,
        part_count: upload.partCount,
        parallel_parts: this.#parallelParts,
        expires_at: seconds() + 86400,
      },
      201,
    );
  }

  #uploadRoute({ method, path, token, body }: MockRequest): MockAnswer {
    const [, id = "", rest = ""] = /^\/v1\/uploads\/([^/]+)(.*)$/.exec(path) ?? [];
    const upload = this.#uploads.get(id);
    if (!upload || token !== upload.token) {
      return refuse(401, "upload_refused", "This upload expired, start again");
    }
    const part = Number(/^\/parts\/(\d+)$/.exec(rest)?.[1]);
    if (method === "PUT" && part >= 1 && part <= upload.partCount) {
      const last = part === upload.partCount;
      const expected = last ? upload.size - (part - 1) * this.#partSize : this.#partSize;
      if (body !== expected) {
        return refuse(422, "validation_failed", "Invalid request", { errors: [] });
      }
      upload.received.add(part);
      return ok(null);
    }
    if (method === "DELETE" && rest === "") {
      this.#uploads.delete(id);
      return ok(null);
    }
    if (method === "POST" && rest === "/complete") {
      return this.#complete(id, upload);
    }
    return refuse(404, "not_found", "Route not found");
  }

  #complete(id: string, upload: MockUpload): MockAnswer {
    const missing = Array.from({ length: upload.partCount }, (_, index) => index + 1).filter(
      (part) => !upload.received.has(part),
    );
    if (missing.length > 0) {
      return refuse(409, "upload_incomplete", "Parts are missing", { missing });
    }
    this.#uploads.delete(id);
    if (BLOCKED.test(upload.name)) {
      return refuse(422, "file_type_blocked", "This file type is not allowed");
    }
    const file = fileId(this.#count);
    const code = `CODE${this.#count}`;
    this.#codes.add(code);
    const extension = /\.([a-z0-9]+)$/i.exec(upload.name)?.[1]?.toLowerCase() ?? "";
    const direct = `https://files.example.com/${file}${extension && `.${extension}`}`;
    return ok(
      {
        id: file,
        url: upload.visibility === "private" ? `https://private.example.com/${file}` : direct,
        thumbnail_state: "none",
        thumbnail_url: null,
        name: upload.name,
        extension,
        type: "application/octet-stream",
        category: "other",
        size: upload.size,
        visibility: upload.visibility,
        uploaded_at: seconds(),
        expires_at: seconds() + upload.duration,
        deletion_url: `${window.location.origin}/delete#${code}`,
      },
      201,
    );
  }

  #next(kind: string): string {
    this.#count += 1;
    return `${kind}-${this.#count}`;
  }
}

function seconds(): number {
  return Math.round(Date.now() / 1000);
}

function field(body: unknown, name: string): unknown {
  return Reflect.get(Object(body), name);
}

/** 10 letters and digits that look random and are the same at each run. */
function fileId(number: number): string {
  let state = number * 2_654_435_761;
  return Array.from({ length: 10 }, () => {
    state = (state * 48_271 + 11) % 2_147_483_647;
    return (state % 36).toString(36);
  }).join("");
}
