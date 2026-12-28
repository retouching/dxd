import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode, Ref } from "react";
import type { SiteAccount } from "@/admin/accounts";
import type { OwnedCounts } from "@/admin/content";
import { describeSanction, describeStorage } from "@/admin/describe";
import type { AccountTab } from "@/components/panel/admin/accounts/openedAccount";
import { ROLES } from "@/components/panel/admin/accounts/roles";
import { BackLink } from "@/components/panel/BackLink";
import { tab as tabLook } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { formatDate } from "@/upload/format";

interface AccountHeadProps {
  account: SiteAccount;
  /** They are missing when the server did not count. */
  counts: OwnedCounts | undefined;
  /** The tab that is open. */
  tab: AccountTab;
  heading: Ref<HTMLHeadingElement>;
  search: ReactNode;
}

/** Who an account is, and the tabs of its page. */
export function AccountHead({
  account,
  counts,
  tab,
  heading,
  search,
}: AccountHeadProps): ReactElement {
  const sanction = describeSanction(account);
  const tabs = [
    { name: "account", to: "/admin/accounts/$account", label: "Account", count: undefined },
    { name: "files", to: "/admin/accounts/$account/files", label: "Files", count: counts?.files },
    {
      name: "albums",
      to: "/admin/accounts/$account/albums",
      label: "Albums",
      count: counts?.albums,
    },
  ] as const;
  return (
    <PageHead
      title={account.username}
      heading={heading}
      back={<BackLink to="/admin/accounts" page="Accounts" />}
      search={search}
      note={
        <>
          <p>
            {ROLES[account.role]} since {formatDate(account.created_at)}, {describeStorage(account)}{" "}
            used
          </p>
          {sanction && <p className="text-alert mt-1 font-bold">{sanction}</p>}
        </>
      }
      tabs={
        <nav aria-label="Pages of the account" className="flex gap-1.5">
          {tabs.map(({ name, to, label, count }) => (
            <Link
              key={name}
              to={to}
              params={{ account: account.id }}
              activeOptions={{ exact: true, includeSearch: false }}
              aria-current={name === tab ? "page" : undefined}
              className={tabLook(name === tab)}
            >
              {label}
              {count !== undefined && (
                <span className="tabular-nums max-[359px]:hidden">
                  {new Intl.NumberFormat("en").format(count)}
                </span>
              )}
            </Link>
          ))}
        </nav>
      }
    />
  );
}
