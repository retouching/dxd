import type { ComponentChildren, VNode } from "preact";
import { useCallback, useRef } from "preact/hooks";
import type { SiteAccounts } from "@/admin/accounts";
import type { SiteContent } from "@/admin/content";
import { AccountHead } from "@/components/panel/admin/accounts/AccountHead";
import type { AccountTab, OpenedAccount } from "@/components/panel/admin/accounts/openedAccount";
import { BackLink } from "@/components/panel/BackLink";
import { Loaded } from "@/components/panel/ListView";
import { PageHead } from "@/components/panel/PageHead";
import { useLoad } from "@/library/useLoad";

interface AccountPageProps {
  accounts: SiteAccounts;
  content: SiteContent;
  id: string;
  /** The tab that is open. */
  tab: AccountTab;
  /** The search of the tab, when it shows a list. */
  search?: ComponentChildren;
  /** What is below the tabs. */
  children: (opened: OpenedAccount) => ComponentChildren;
}

/** Everything about one account. Its head stays here while an admin turns between the tabs, so the keyboard keeps its place. */
export function AccountPage({
  accounts,
  content,
  id,
  tab,
  search,
  children,
}: AccountPageProps): VNode {
  const heading = useRef<HTMLHeadingElement>(null);
  const load = useLoad(
    useCallback(
      async (signal: AbortSignal) => {
        const [account, counts] = await Promise.all([
          accounts.one(id, signal),
          content.count(id, signal).catch(() => undefined), // the tabs work without their numbers
        ]);
        return { account, counts };
      },
      [accounts, content, id],
    ),
  );
  return (
    <>
      {load.state.status === "ready" ? (
        <AccountHead {...load.state.value} tab={tab} heading={heading} search={search} />
      ) : (
        <PageHead title="Account" back={<BackLink to="/admin/accounts" page="Accounts" />} />
      )}
      <Loaded load={load}>
        {({ account }) => children({ account, heading, onChange: load.reload })}
      </Loaded>
    </>
  );
}
