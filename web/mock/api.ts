import type { SiteConfig } from "@/upload/types";
import { type MockAccount, MockAccounts, type MockInvite } from "./accounts";
import { adminRoutes } from "./admin/admin";
import { MockSite, type MockSiteOptions } from "./admin/site";
import { field, type MockAnswer, type MockRequest, ok, refuse, seconds } from "./answer";
import { mockConfig } from "./config";
import { type MockAlbum, type MockFile, MockLibrary } from "./library";
import { guard, ownSettings } from "./settings";

// Answers like the API of docs/api.md, for the routes that the site calls. Nothing leaves the page.

interface MockUpload {
  name: string;
  size: number;
  password: string | undefined;
  duration: number | null;
  /** The username of the account that sends it. */
  owner: string | null;
  token: string;
  partCount: number;
  received: Set<number>;
  /** Whether the antivirus has read the file. */
  scanned: boolean;
}

export interface MockOptions extends MockSiteOptions {
  config?: SiteConfig;
  accounts?: readonly MockAccount[];
  /** The invites that work, each with its code. */
  invites?: readonly Partial<MockInvite>[];
  /** Codes of the reset links that work, each with the username of its account. */
  resets?: Readonly<Record<string, string>>;
  partSize?: number;
  parallelParts?: number;
  /** Deletion codes that work from the start. */
  codes?: readonly string[];
  /** The files that are online, the most recent first. */
  files?: readonly MockFile[];
  albums?: readonly MockAlbum[];
  /** Whether an antivirus reads each file. The first request that ends an upload then comes back before the verdict. */
  antivirus?: boolean;
}

const BLOCKED = /\.(exe|msi|bat|cmd|ps1|scr|jar)$/i;
/** What the antivirus refuses. */
const INFECTED = /virus/i;
const FIELDS = ["name", "size", "visibility", "duration", "password", "remove_metadata"];

export class MockApi {
  /** Every request, the first one first. */
  readonly requests: MockRequest[] = [];
  readonly library: MockLibrary;
  readonly site: MockSite;
  readonly #partSize: number;
  readonly #parallelParts: number;
  readonly accounts: MockAccounts;
  readonly #antivirus: boolean;
  /** Each anonymous session, and whether its captcha is solved. */
  readonly #sessions = new Map<string, boolean>();
  readonly #uploads = new Map<string, MockUpload>();
  readonly #codes: Set<string>;
  readonly #failures: { request: RegExp; answer: MockAnswer | "no answer" }[] = [];
  #allowed = 0;
  #count = 0;

  constructor({
    config = mockConfig(),
    accounts = [],
    invites = [],
    resets = {},
    partSize = 16_777_216,
    parallelParts = 4,
    codes = [],
    files = [],
    albums = [],
    antivirus = false,
    ...site
  }: MockOptions) {
    this.site = new MockSite(config, site);
    this.library = new MockLibrary(files, albums);
    this.#codes = new Set(codes);
    this.accounts = new MockAccounts(accounts, invites, resets);
    this.#partSize = partSize;
    this.#parallelParts = parallelParts;
    this.#antivirus = antivirus;
  }

  /** Gives this answer to the next request that looks like "POST /v1/uploads". Without an answer, the connection fails. */
  failNext(request: RegExp, answer: MockAnswer | "no answer" = "no answer"): void {
    this.#failures.push({ request, answer });
  }

  /** Ends every session, as time does. The ones of accounts can be renewed. */
  expireSessions(): void {
    this.#sessions.clear();
    this.accounts.expire();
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
        return ok({
          ...this.site.config,
          upload: { part_size: this.#partSize, parallel_parts: this.#parallelParts },
        });
      case "GET /v1/pages/faq":
      case "GET /v1/pages/privacy":
      case "GET /v1/pages/terms":
        return this.#page(request.path);
      case "POST /v1/auth/anonymous": {
        const token = this.#next("session");
        this.#sessions.set(token, false);
        return ok({ access_token: token, access_expires_at: seconds() + 300 }, 201);
      }
      case "POST /v1/auth/captcha":
        return this.#inSession(request, () => this.#solve(request));
      case "POST /v1/auth/register":
        return this.#afterCaptcha(request, () =>
          this.accounts.register(request, this.site.config.registration_mode),
        );
      case "POST /v1/auth/password-reset":
        return this.#afterCaptcha(request, () => this.accounts.resetPassword(request));
      case "POST /v1/auth/login":
        return this.#afterCaptcha(request, () => this.accounts.logIn(request));
      case "POST /v1/auth/login/two-factor":
        return this.accounts.confirm(request);
      case "POST /v1/auth/passkey/options":
        return this.#afterCaptcha(request, () => this.accounts.startPasskey());
      case "POST /v1/auth/passkey":
        return this.accounts.endPasskey(request);
      case "POST /v1/auth/refresh":
        return this.accounts.renew(request);
      case "POST /v1/auth/logout":
        return this.accounts.logOut(request);
      case "GET /v1/me":
        return this.#describe(this.accounts.of(request.token));
      case "POST /v1/uploads":
        return this.accounts.of(request.token)
          ? this.#start(request.body, this.accounts.of(request.token)?.username ?? null)
          : this.#inSession(request, () => this.#start(request.body, null));
      case "POST /v1/deletions":
        return this.#codes.delete(String(field(request.body, "code")))
          ? ok(null)
          : refuse(404, "link_invalid", "This link is invalid or expired");
      default:
        return (
          this.library.anyone(request) ??
          this.#ofAccount(request) ??
          (request.path.startsWith("/v1/uploads/")
            ? this.#uploadRoute(request)
            : refuse(401, "unauthenticated", "Invalid session"))
        );
    }
  }

  /** Answers a route that needs an account. */
  #ofAccount(request: MockRequest): MockAnswer | undefined {
    const account = this.accounts.of(request.token);
    return (
      account &&
      (guard(request, account, this.accounts) ??
        ownSettings(request, account, this.accounts) ??
        adminRoutes(request, {
          accounts: this.accounts,
          library: this.library,
          site: this.site,
        }) ??
        this.library.own(request, account.username))
    );
  }

  #inSession({ token }: MockRequest, action: () => MockAnswer): MockAnswer {
    return token !== undefined && this.#sessions.has(token)
      ? action()
      : refuse(401, "unauthenticated", "Invalid session");
  }

  /** Runs a login, a registration or a password reset, which needs a solved captcha in its session. */
  #afterCaptcha(request: MockRequest, action: () => MockAnswer): MockAnswer {
    return this.#inSession(request, () =>
      this.site.config.captcha && !this.#sessions.get(request.token ?? "")
        ? refuse(403, "captcha_required", "Solve the captcha first")
        : action(),
    );
  }

  #page(path: string): MockAnswer {
    const page = this.site.pages.find(({ name, enabled }) => enabled && path.endsWith(`/${name}`));
    return page
      ? ok({ name: page.name, content: page.content, updated_at: page.updated_at })
      : refuse(404, "not_found", "Page not found");
  }

  #describe(account: MockAccount | undefined): MockAnswer {
    return account
      ? ok({
          username: account.username,
          role: account.role ?? "user",
          two_factor: account.code !== undefined,
          storage: {
            used: this.library.used(account.username) + (account.elsewhere ?? 0),
            limit: account.storage_limit ?? null,
          },
          limits: this.site.config.limits.user,
          api_key: account.api_key === undefined ? null : { created_at: account.api_key },
        })
      : refuse(401, "unauthenticated", "Invalid session");
  }

  #solve({ token = "", body }: MockRequest): MockAnswer {
    if (!this.site.config.captcha) {
      return refuse(404, "not_found", "Captcha not found");
    }
    if (field(body, "captcha") === "wrong") {
      return refuse(403, "captcha_refused", "Solve a new captcha");
    }
    this.#sessions.set(token, true);
    this.#allowed = this.site.config.captcha.uploads;
    return ok(null);
  }

  #start(body: unknown, owner: string | null): MockAnswer {
    const unknown = Object.keys(Object(body)).filter((key) => !FIELDS.includes(key));
    const [name, size, duration] = ["name", "size", "duration"].map((key) => field(body, key));
    const password = field(body, "password");
    if (
      unknown.length > 0 ||
      typeof name !== "string" ||
      typeof size !== "number" ||
      !(duration === null || typeof duration === "number") ||
      (field(body, "visibility") === "private") !== (typeof password === "string")
    ) {
      return refuse(422, "validation_failed", "Invalid request", { errors: [] });
    }
    const limits = this.site.config.limits[owner === null ? "anonymous" : "user"];
    if (duration === null && !limits.permanent) {
      return refuse(403, "permanent_files_disabled", "Permanent files are disabled");
    }
    const { max_size: limit } = limits;
    if (limit !== null && size > limit) {
      return refuse(413, "file_too_large", "The file is too large", { limit });
    }
    if (this.site.config.captcha && owner === null) {
      if (this.#allowed === 0) {
        return refuse(403, "captcha_required", "Solve the captcha first");
      }
      this.#allowed -= 1;
    }
    const id = this.#next("upload");
    const upload: MockUpload = {
      name,
      size,
      password: typeof password === "string" ? password : undefined,
      duration,
      owner,
      token: `token of ${id}`,
      partCount: Math.max(1, Math.ceil(size / this.#partSize)),
      received: new Set(),
      scanned: !this.#antivirus,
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
    if (BLOCKED.test(upload.name)) {
      this.#uploads.delete(id);
      return refuse(422, "file_type_blocked", "This file type is not allowed");
    }
    if (!upload.scanned) {
      upload.scanned = true;
      return ok({ scanning: true }, 202);
    }
    this.#uploads.delete(id);
    if (this.#antivirus && INFECTED.test(upload.name)) {
      return refuse(422, "file_infected", "The antivirus refused this file");
    }
    const code = `CODE${this.#count}`;
    this.#codes.add(code);
    const file: MockFile = {
      id: fileId(this.#count),
      name: upload.name,
      owner: upload.owner,
      size: upload.size,
      expires_at: upload.duration === null ? null : seconds() + upload.duration,
      ...(upload.password !== undefined && { password: upload.password }),
    };
    this.library.add(file);
    return ok(
      {
        ...this.library.describeFile(file),
        ...(upload.owner === null && {
          deletion_url: `${window.location.origin}/delete#${code}`,
        }),
      },
      201,
    );
  }

  #next(kind: string): string {
    this.#count += 1;
    return `${kind}-${this.#count}`;
  }
}

/** 10 letters and digits that look random and are the same at each run. */
function fileId(number: number): string {
  let state = number * 2_654_435_761;
  return Array.from({ length: 10 }, () => {
    state = (state * 48_271 + 11) % 2_147_483_647;
    return (state % 36).toString(36);
  }).join("");
}
