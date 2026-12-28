import type { SiteSettings } from "@/admin/site";
import { field, type MockAnswer, type MockRequest, ok, refuse } from "../answer";
import type { MockSite } from "./site";

const MISSING = refuse(404, "not_found", "Not found");
const INVALID = refuse(422, "validation_failed", "Invalid request", { errors: [] });
const TYPE = /^\.?[a-z0-9]{1,16}$|^[\w.+-]+\/[\w.+-]+$/i;

/** Answers a request of an admin about the storages, the pages and the settings. */
export function controlRoutes(request: MockRequest, site: MockSite): MockAnswer | undefined {
  const { method, path, body } = request;
  const [, part, name = ""] =
    /^\/v1\/admin\/(storages|pages|settings)(?:\/([^/?]+))?$/.exec(path) ?? [];
  switch (part && `${method} ${part}`) {
    case "GET storages":
      return ok(site.storages.map((storage) => ({ url_path: "/", anonymous_used: 0, ...storage })));
    case "PATCH storages": {
      const enabled = field(body, "enabled");
      return typeof enabled === "boolean" ? found(site.turnStorage(name, enabled)) : INVALID;
    }
    case "GET pages":
      return ok(site.pages);
    case "PUT pages": {
      const [content, enabled] = [field(body, "content"), field(body, "enabled")];
      return typeof content === "string" &&
        typeof enabled === "boolean" &&
        content.length <= 100_000
        ? found(site.savePage(name, content, enabled))
        : INVALID;
    }
    case "GET settings":
      return ok(site.settings);
    case "PATCH settings":
      return changeSettings(Object(body), site);
    default:
      return undefined;
  }
}

function found(value: unknown): MockAnswer {
  return value === undefined ? MISSING : ok(value);
}

/** The server sorts the blocked types, in lowercase and without the dot of extensions. */
function normalize(types: readonly string[]): readonly string[] {
  return [...new Set(types.map((type) => type.toLowerCase().replace(/^\./, "")))].sort();
}

function changeSettings(changes: Partial<SiteSettings>, site: MockSite): MockAnswer {
  const types = changes.blocked_types ?? [];
  if (
    Object.keys(changes).some((name) => !(name in site.settings)) ||
    !types.every((type) => TYPE.test(type))
  ) {
    return INVALID;
  }
  site.settings = {
    ...site.settings,
    ...changes,
    ...(changes.blocked_types && { blocked_types: normalize(types) }),
  };
  return ok(site.settings);
}
