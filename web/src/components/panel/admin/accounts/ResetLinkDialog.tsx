import type { VNode } from "preact";
import { useState } from "preact/hooks";
import type { ResetLink } from "@/admin/accounts";
import { Secret } from "@/components/panel/account/Secret";
import { Dialog } from "@/components/panel/Dialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { panelButton } from "@/components/panel/look";
import { formatDate } from "@/upload/format";

interface ResetLinkDialogProps {
  username: string;
  create: () => Promise<ResetLink>;
  onClose: () => void;
}

/** Creates a link that changes the password of an account, then shows it once. */
export function ResetLinkDialog({ username, create, onClose }: ResetLinkDialogProps): VNode {
  const [link, setLink] = useState<ResetLink>();
  if (link) {
    return (
      <Dialog title="The reset link is ready" onClose={onClose}>
        <div className="mt-2 grid gap-3">
          <p className="text-pretty">
            Send it to {username}. It works once, until {formatDate(link.expires_at)}. The site does
            not show it again.
          </p>
          <Secret name="link" value={link.url} />
          <button type="button" onClick={onClose} className={panelButton("other")}>
            Close
          </button>
        </div>
      </Dialog>
    );
  }
  return (
    <FormDialog
      title={`Create a reset link for ${username}?`}
      text={
        <p>
          The link changes the password of the account once, in the next 24 hours. It replaces the
          previous one. Two-factor login stays on.
        </p>
      }
      values={{}}
      send={async () => setLink(await create())}
      texts={{ button: "Create", running: "Creating…", failure: "No link was created." }}
      onClose={onClose}
    />
  );
}
