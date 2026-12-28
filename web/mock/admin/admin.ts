import type { MockAccounts } from "../accounts";
import type { MockAnswer, MockRequest } from "../answer";
import type { MockLibrary } from "../library";
import { accountRoutes } from "./accounts";
import { contentRoutes } from "./content";

/** Answers the routes that are only for admins. */
export function adminRoutes(
  request: MockRequest,
  accounts: MockAccounts,
  library: MockLibrary,
): MockAnswer | undefined {
  return accountRoutes(request, accounts, library) ?? contentRoutes(request, accounts, library);
}
