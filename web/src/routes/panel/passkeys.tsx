import type { ReactElement } from "react";
import { Passkeys } from "@/components/panel/account/Passkeys";
import { PASSKEY_ACTIONS, readWindow } from "@/components/panel/window/actions";
import type { PageProps } from "@/router/routes";

export function Page({ api, rest }: PageProps): ReactElement {
  return <Passkeys settings={api.settings} opened={readWindow(PASSKEY_ACTIONS, rest)} />;
}
