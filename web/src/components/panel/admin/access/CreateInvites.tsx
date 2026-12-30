import type { VNode } from "preact";
import { useState } from "preact/hooks";
import { MOST_INVITES, type NewInvite, type SiteAccess } from "@/admin/access";
import { readWhole, wholeMistake } from "@/admin/numbers";
import { Field } from "@/components/form/Field";
import { Secret } from "@/components/panel/account/Secret";
import { Dialog } from "@/components/panel/Dialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { panelButton } from "@/components/panel/look";
import { formatCount, formatDate } from "@/upload/format";

interface CreateInvitesProps {
  create: SiteAccess["createInvites"];
  onCreated: () => void;
  onClose: () => void;
}

/** Creates invites, then shows their links once. */
export function CreateInvites({ create, onCreated, onClose }: CreateInvitesProps): VNode {
  const [values, setValues] = useState({ count: "1" });
  const [invites, setInvites] = useState<readonly NewInvite[]>([]);
  const [first] = invites;
  if (first) {
    return <Links invites={invites} end={first.expires_at} onClose={onClose} />;
  }
  const countOf = (count: string): number | undefined => readWhole(count, 1, MOST_INVITES);
  return (
    <FormDialog
      title="Create invites"
      text={<p>Each invite creates one account, in the next 15 days.</p>}
      values={values}
      check={({ count }) =>
        countOf(count) === undefined ? { count: wholeMistake(1, MOST_INVITES) } : {}
      }
      send={async ({ count }) => {
        setInvites(await create(countOf(count) ?? 1));
        onCreated();
      }}
      texts={{ button: "Create", running: "Creating…", failure: "No invite was created." }}
      onClose={onClose}
    >
      {(refusals) => (
        <Field
          label="How many"
          name="count"
          inputMode="numeric"
          autoComplete="off"
          value={values.count}
          onChange={(count) => setValues({ count })}
          refusal={refusals.count}
        />
      )}
    </FormDialog>
  );
}

interface LinksProps {
  invites: readonly NewInvite[];
  end: number;
  onClose: () => void;
}

function Links({ invites, end, onClose }: LinksProps): VNode {
  const alone = invites.length === 1;
  return (
    <Dialog
      title={alone ? "The invite is ready" : `${formatCount(invites.length, "invite")} are ready`}
      onClose={onClose}
    >
      <div className="mt-2 grid gap-3">
        <p className="text-pretty">
          {alone
            ? "Send this link to one person. It works"
            : "Send each link to one person. It works"}{" "}
          once, until {formatDate(end)}. The site does not show it again.
        </p>
        <p className="text-pretty">
          People can also type the code, which is the end of the link after the #, on the page that
          creates an account.
        </p>
        <Secret name={alone ? "link" : "links"} value={invites.map(({ url }) => url).join("\n")} />
        <button type="button" onClick={onClose} className={panelButton("other")}>
          Close
        </button>
      </div>
    </Dialog>
  );
}
