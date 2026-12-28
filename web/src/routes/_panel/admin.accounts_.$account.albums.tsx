import { createFileRoute } from "@tanstack/react-router";
import { readListSearch } from "@/library/search";

/** The albums of an account, which its page shows itself. */
export const Route = createFileRoute("/_panel/admin/accounts_/$account/albums")({
  validateSearch: readListSearch,
});
