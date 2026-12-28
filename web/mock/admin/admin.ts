import type { MockAccounts } from "../accounts";
import type { MockAnswer, MockRequest } from "../answer";
import type { MockLibrary } from "../library";
import { accessRoutes } from "./access";
import { accountRoutes } from "./accounts";
import { contentRoutes } from "./content";
import { controlRoutes } from "./control";
import type { MockSite } from "./site";
import { statsRoutes } from "./stats";

interface AdminParts {
  accounts: MockAccounts;
  library: MockLibrary;
  site: MockSite;
}

/** Answers the routes that are only for admins. */
export function adminRoutes(
  request: MockRequest,
  { accounts, library, site }: AdminParts,
): MockAnswer | undefined {
  return (
    accountRoutes(request, accounts, library) ??
    contentRoutes(request, accounts, library) ??
    accessRoutes(request, accounts, site) ??
    controlRoutes(request, site) ??
    statsRoutes(request, accounts, library, site)
  );
}
