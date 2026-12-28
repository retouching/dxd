import type { ComponentChildren, VNode } from "preact";
import { panelButton } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { Link } from "@/router/Link";

/** Keeps the pages of admins away from the other accounts. The API refuses them too. */
export function AdminOnly({ children }: { children: ComponentChildren }): ComponentChildren {
  const { account } = usePanel();
  return account.role === "user" ? <Refused /> : children;
}

function Refused(): VNode {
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
