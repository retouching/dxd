import { createFileRoute } from "@tanstack/react-router";
import { readListSearch } from "@/library/search";

/** The files of an account, which its page shows itself. */
export const Route = createFileRoute("/_panel/admin/accounts_/$account/files")({
  validateSearch: readListSearch,
});
