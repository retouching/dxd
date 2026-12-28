import { Link } from "@tanstack/react-router";
import type { ReactElement, ReactNode } from "react";
import { panelButton } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";

/** Keeps the pages of admins away from the other accounts. The API refuses them too. */
export function AdminOnly({ children }: { children: ReactNode }): ReactNode {
  const { account } = usePanel();
  return account.role === "user" ? <Refused /> : children;
}

function Refused(): ReactElement {
  return (
    <>
      <PageHead title="Only admins can open this page" />
      <div className="grid justify-items-start gap-3 pt-4">
        <p>Your account is not the one of an admin.</p>
        <Link to="/files" className={panelButton("main")}>
          Go to your files
        </Link>
      </div>
    </>
  );
}
