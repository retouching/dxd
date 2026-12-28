import { type AddressBlock, type Invite, RANGE_MISTAKE, type SiteAccess } from "@/admin/access";
import type { AccountCalls } from "@/api/accountCalls";
import { endAfter } from "@/api/admin/accounts";
import { hasCode } from "@/api/errors";
import type { Fields } from "@/api/fields";

function readInvite(invite: Fields): Invite {
  return {
    id: invite.text("id"),
    created_at: invite.number("created_at"),
    expires_at: invite.number("expires_at"),
  };
}

function readBlock(block: Fields): AddressBlock {
  return {
    id: block.text("id"),
    range: block.text("range"),
    until: block.numberOrNull("until"),
    created_at: block.number("created_at"),
  };
}

export function siteAccess(
  admin: string,
  { askAll, change, pages, remove }: AccountCalls,
): SiteAccess {
  const [invites, blocks] = [`${admin}/invites`, `${admin}/ip-blocks`];
  return {
    invites: pages(invites, readInvite),
    createInvites: (count) =>
      askAll("POST", invites, { count }, (invite) => ({
        ...readInvite(invite),
        url: invite.text("url"),
      })),
    cancelInvite: (id) => remove(`${invites}/${encodeURIComponent(id)}`),
    blocks: pages(blocks, readBlock),
    block: async (range, duration) => {
      try {
        await change("POST", blocks, { range, until: endAfter(duration) });
      } catch (error) {
        throw hasCode(error, "validation_failed") ? new Error(RANGE_MISTAKE) : error;
      }
    },
    unblock: (id) => remove(`${blocks}/${encodeURIComponent(id)}`),
  };
}
