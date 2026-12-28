import { Link, useNavigate } from "@tanstack/react-router";
import type { ReactElement } from "react";
import type { SiteAccess } from "@/admin/access";
import { CreateInvites } from "@/components/panel/admin/access/CreateInvites";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { ListView } from "@/components/panel/ListView";
import { panelButton, ROW_BUTTON } from "@/components/panel/look";
import { PageHead } from "@/components/panel/PageHead";
import { usePanel } from "@/components/panel/panelContext";
import { SettingRows } from "@/components/panel/SettingRows";
import { useListPage } from "@/components/panel/useListPage";
import { ABOVE, type INVITE_ACTIONS, type OpenWindow } from "@/components/panel/window/actions";
import { Subject } from "@/components/panel/window/Subject";
import type { ListQuery } from "@/library/types";
import { formatDate } from "@/upload/format";
import type { SiteConfig } from "@/upload/types";

/** What an invite does, which depends on who can register. */
const NOTES: Readonly<Record<SiteConfig["registration_mode"], string>> = {
  invite: "The link of an invite is shown once, when you create it.",
  open: "Registration is open to everyone, so nobody needs an invite.",
  disabled: "Registration is closed, so invites do not work.",
};

interface InvitesProps {
  access: SiteAccess;
  /** The window above the list. */
  opened: OpenWindow<keyof typeof INVITE_ACTIONS> | undefined;
  query: ListQuery;
  onQuery: (query: ListQuery) => void;
}

/** The invites that nobody used yet. */
export function Invites({ access, opened, query, onQuery }: InvitesProps): ReactElement {
  const { config, refresh } = usePanel();
  const navigate = useNavigate();
  const { list, visible, heading, close, done } = useListPage({
    load: access.invites,
    query,
    opened: opened !== undefined,
    toPage: () =>
      navigate({ to: "/admin/invites", search: true, replace: true, resetScroll: false }),
  });
  return (
    <>
      <PageHead
        title="Invites"
        heading={heading}
        note={
          <>
            {NOTES[config.registration_mode]}
            {config.registration_mode !== "invite" && (
              <>
                {" "}
                Change it in{" "}
                <Link to="/admin/settings" className="text-link hover:text-accent-dark underline">
                  Settings
                </Link>
                .
              </>
            )}
          </>
        }
      >
        <Link
          to="/admin/invites/$action/{-$item}"
          params={{ action: "new" }}
          {...ABOVE}
          className={panelButton("main")}
        >
          Create invites
        </Link>
      </PageHead>
      <ListView
        load={list}
        onPage={(page) => onQuery({ ...query, page })}
        empty="No invite is waiting for somebody."
      >
        {(invites) => (
          <SettingRows
            label="Invites"
            rows={invites.map(({ id, created_at: created, expires_at: end }) => ({
              id,
              title: `Works until ${formatDate(end)}`,
              text: `Created on ${formatDate(created)}`,
              action: (
                <Link
                  to="/admin/invites/$action/{-$item}"
                  params={{ action: "revoke", item: id }}
                  {...ABOVE}
                  aria-label={`Revoke the invite of ${formatDate(created)}`}
                  className={ROW_BUTTON}
                >
                  Revoke
                </Link>
              ),
            }))}
          />
        )}
      </ListView>
      {opened?.action === "new" && (
        <CreateInvites
          create={access.createInvites}
          onCreated={() => {
            list.reload();
            refresh();
          }}
          onClose={close}
        />
      )}
      {opened?.action === "revoke" && visible && (
        <Subject
          key={opened.item}
          item={visible.find(({ id }) => id === opened.item)}
          load={() => Promise.reject(new Error("This invite is not on this page of the list."))}
          onClose={close}
        >
          {({ id, created_at: created }) => (
            <ConfirmDialog
              title="Revoke this invite?"
              text={`Its link, created on ${formatDate(created)}, stops working at once.`}
              button="Revoke"
              running="Revoking…"
              action={async () => {
                await access.cancelInvite(id);
                done("The invite is revoked.");
              }}
              onClose={close}
            />
          )}
        </Subject>
      )}
    </>
  );
}
