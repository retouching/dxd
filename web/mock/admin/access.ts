import type { MockAccounts, MockInvite } from "../accounts";
import { field, type MockAnswer, type MockRequest, ok, refuse, seconds } from "../answer";
import { page } from "../library";
import { untilOf } from "./accounts";
import type { MockBlock, MockSite } from "./site";

const MISSING = refuse(404, "not_found", "Not found");
const INVALID = refuse(422, "validation_failed", "Invalid request", { errors: [] });
const RANGE = /^(\d{1,3}(\.\d{1,3}){3}|[\da-f]*:[\da-f:]*)(\/\d{1,3})?$/i;

/** Answers a request of an admin about the invites and the blocked addresses. */
export function accessRoutes(
  request: MockRequest,
  accounts: MockAccounts,
  site: MockSite,
): MockAnswer | undefined {
  const [, list, id] =
    /^\/v1\/admin\/(invites|ip-blocks)(?:\/([^/?]+))?(?:\?|$)/.exec(request.path) ?? [];
  if (list === undefined) {
    return undefined;
  }
  return list === "invites" ? invites(request, accounts, id) : blocks(request, site, id);
}

function listOf(path: string, all: readonly unknown[]): MockAnswer {
  const { meta, items } = page(path, all);
  return { status: 200, body: { data: items, meta } };
}

function invites(
  { method, path, body }: MockRequest,
  accounts: MockAccounts,
  id: string | undefined,
): MockAnswer {
  const describe = ({ code, ...invite }: MockInvite): unknown => invite;
  if (method === "GET") {
    return listOf(path, accounts.invites.map(describe));
  }
  if (id !== undefined) {
    return accounts.cancelInvite(id) ? ok(null) : MISSING;
  }
  const count = field(body, "count");
  if (typeof count !== "number" || count < 1 || count > 100) {
    return INVALID;
  }
  const created = Array.from({ length: count }, () => accounts.addInvite());
  const url = `${window.location.origin}/register`;
  return ok(
    created.map(({ code, ...invite }) => ({ ...invite, url: `${url}#${code}` })),
    201,
  );
}

function blocks(
  { method, path, body }: MockRequest,
  site: MockSite,
  id: string | undefined,
): MockAnswer {
  const describe = (block: MockBlock): unknown => ({ created_at: seconds(), ...block });
  if (method === "GET") {
    return listOf(path, site.blocks.map(describe));
  }
  if (id !== undefined) {
    return site.unblock(id) ? ok(null) : MISSING;
  }
  const range = field(body, "range");
  return typeof range === "string" && RANGE.test(range)
    ? ok(describe(site.block(range, untilOf(body))), 201)
    : INVALID;
}
