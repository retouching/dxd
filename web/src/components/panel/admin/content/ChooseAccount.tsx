import { Link } from "@tanstack/react-router";
import { type ReactElement, useCallback, useState } from "react";
import type { SiteAccount } from "@/admin/accounts";
import { describeStorage } from "@/admin/describe";
import { Dialog } from "@/components/panel/Dialog";
import { Loaded } from "@/components/panel/ListView";
import { CHOICE, panelButton } from "@/components/panel/look";
import { SearchField } from "@/components/panel/SearchField";
import type { LoadList } from "@/library/types";
import { useLoad } from "@/library/useLoad";

interface ChooseAccountProps {
  /** What the page of the account opens on. */
  kind: "files" | "albums";
  accounts: LoadList<SiteAccount>;
  onClose: () => void;
}

/** One link per account. The search finds the ones that are not on the first page. */
export function ChooseAccount({ kind, accounts, onClose }: ChooseAccountProps): ReactElement {
  const [search, setSearch] = useState("");
  const list = useLoad(
    useCallback((signal) => accounts({ page: 1, search }, signal), [accounts, search]),
  );
  return (
    <Dialog title={`Show the ${kind} of one account`} onClose={onClose}>
      <div className="mt-3 grid gap-2">
        <SearchField label="Search by username" value={search} onSearch={setSearch} />
        <div className="scroller max-h-64">
          <Loaded load={list}>
            {({ items }) =>
              items.length === 0 ? (
                <p className="border-ink border-t-2 border-dotted py-6 text-center">
                  No account has “{search}” in its username.
                </p>
              ) : (
                <ul aria-label="Accounts">
                  {items.map((account) => (
                    <li key={account.id} className="border-ink border-t-2 border-dotted">
                      <Link
                        to={`/admin/accounts/$account/${kind}`}
                        params={{ account: account.id }}
                        replace
                        className={CHOICE}
                      >
                        <b className="min-w-0 wrap-anywhere">{account.username}</b>
                        <span className="shrink-0">{describeStorage(account)}</span>
                      </Link>
                    </li>
                  ))}
                </ul>
              )
            }
          </Loaded>
        </div>
        <button
          type="button"
          onClick={onClose}
          className={`${panelButton("other")} mt-1 justify-self-end`}
        >
          Cancel
        </button>
      </div>
    </Dialog>
  );
}
