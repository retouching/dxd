import type { ReactElement } from "react";
import { AccountPage } from "@/components/panel/account/Account";
import { ACCOUNT_ACTIONS, readWindow } from "@/components/panel/window/actions";
import { useRouter } from "@/router/routerContext";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): ReactElement {
  const { go } = useRouter();
  return (
    <AccountPage
      settings={api.settings}
      opened={readWindow(ACCOUNT_ACTIONS, rest)?.action}
      onDeleted={async () => {
        await api.logOut(); // the browser forgets the session
        await go("/");
      }}
    />
  );
}
