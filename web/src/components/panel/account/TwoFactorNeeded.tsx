import { Link, useNavigate } from "@tanstack/react-router";
import { type ReactElement, useRef } from "react";
import type { AccountSettings } from "@/account/settings";
import { TwoFactor } from "@/components/panel/account/TwoFactor";
import { panelButton } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { ABOVE } from "@/components/panel/window/actions";
import { useWindow } from "@/components/panel/window/useWindow";

interface TwoFactorNeededProps {
  settings: AccountSettings;
  /** The window that sets it up is open. */
  opened: boolean;
}

/** What an admin sees in the place of every page, until two-factor login is on. */
export function TwoFactorNeeded({ settings, opened }: TwoFactorNeededProps): ReactElement {
  const { account } = usePanel();
  const heading = useRef<HTMLHeadingElement>(null);
  const navigate = useNavigate();
  const { close } = useWindow(opened, heading, () =>
    navigate({ to: "/account", search: true, replace: true, resetScroll: false }),
  );
  const root = account.role === "root";
  return (
    <>
      <PageHead title="Two-factor login needed" heading={heading} />
      <div className="grid max-w-prose justify-items-start gap-3 pt-4">
        <p className="text-pretty">
          The accounts of admins only open with two-factor login. The files and the other pages come
          back once it is on.
        </p>
        {root ? (
          <p className="text-pretty">
            For the root account, run{" "}
            <code translate="no" className="bg-tile px-1">
              dxd root totp
            </code>{" "}
            on the server, then log in again.
          </p>
        ) : (
          <Link
            to="/account/$action"
            params={{ action: "two-factor" }}
            {...ABOVE}
            className={panelButton("main")}
          >
            Set it up
          </Link>
        )}
      </div>
      {opened && !root && <TwoFactor settings={settings} onDone={close} onClose={close} />}
    </>
  );
}
