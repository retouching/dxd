import { screen, waitFor, within } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import { mockConfig } from "../mock/config";
import { openAdmin } from "./support/admin";
import { closed, dialog, row } from "./support/panel";

const NOW = Math.floor(Date.now() / 1000);
const DAY = 86_400;

function count(list: string): number {
  return within(screen.getByRole("list", { name: list })).getAllByRole("listitem").length;
}

afterEach(() => vi.unstubAllGlobals());

describe("the invites", () => {
  it("show their links once, when an admin creates them", async () => {
    const { user, mock, path } = await openAdmin("/admin/invites");
    expect(await screen.findByText("No invite is waiting for somebody.")).toBeVisible();
    await user.click(screen.getByRole("link", { name: "Create invites" }));
    await screen.findByRole("dialog", { name: "Create invites" });
    expect(path()).toBe("/admin/invites/new");
    await user.clear(dialog().getByLabelText("How many"));
    await user.type(dialog().getByLabelText("How many"), "101{Enter}");
    expect(dialog().getByText("Enter a whole number from 1 to 100.")).toHaveRole("alert");
    await user.clear(dialog().getByLabelText("How many"));
    await user.type(dialog().getByLabelText("How many"), "3{Enter}");
    await screen.findByRole("dialog", { name: "3 invites are ready" });
    expect(dialog().getByText(/^People can also type the code/)).toBeVisible();
    await user.click(dialog().getByRole("button", { name: "Copy the links" }));
    const links = (await navigator.clipboard.readText()).split("\n");
    expect(links).toHaveLength(3);
    expect(links[0]).toMatch(/\/register#INVITE\d+$/);
    await user.click(dialog().getByRole("button", { name: "Close" }));
    await closed();
    expect(path()).toBe("/admin/invites");
    await waitFor(() => expect(count("Invites")).toBe(3));
    expect(screen.queryByText(/#INVITE/)).not.toBeInTheDocument();
    expect(mock.requests.filter(({ method }) => method === "POST").at(-1)?.body).toEqual({
      count: 3,
    });
  });

  it("can be revoked", async () => {
    const { user, path } = await openAdmin("/admin/invites", {
      invites: [{ id: "one" }, { id: "two" }],
    });
    await waitFor(() => expect(count("Invites")).toBe(2));
    const [first] = screen.getAllByRole("link", { name: /^Revoke the invite of / });
    await user.click(first ?? document.body);
    await screen.findByRole("dialog", { name: "Revoke this invite?" });
    expect(path()).toBe("/admin/invites/revoke/one");
    await user.click(dialog().getByRole("button", { name: "Revoke" }));
    await closed();
    await waitFor(() => expect(count("Invites")).toBe(1));
    expect(screen.getByText("The invite is revoked.")).toBeVisible();
  });

  it.each([
    ["open", /^Registration is open to everyone, so nobody needs an invite\./],
    ["disabled", /^Registration is closed, so invites do not work\./],
  ] as const)("say what they do when registration is %s", async (mode, text) => {
    await openAdmin("/admin/invites", { config: mockConfig({ registration_mode: mode }) });
    expect(await screen.findByText(text)).toBeVisible();
    const link = within(screen.getByRole("main")).getByRole("link", { name: "Settings" });
    expect(link).toHaveAttribute("href", "/admin/settings");
  });

  it("say when the one of a link is gone", async () => {
    await openAdmin("/admin/invites/revoke/gone");
    await screen.findByRole("dialog", { name: "This link does not work" });
    expect(screen.getByText("This invite is not on this page of the list.")).toBeVisible();
  });
});

describe("the blocked addresses", () => {
  it("are blocked for a time or for good", async () => {
    const { user, mock, path } = await openAdmin("/admin/blocks");
    expect(await screen.findByText("No address is blocked.")).toBeVisible();
    await user.click(screen.getByRole("link", { name: "Block an address" }));
    await screen.findByRole("dialog", { name: "Block an address" });
    expect(path()).toBe("/admin/blocks/new");
    const field = dialog().getByLabelText("Address or range");
    await user.type(field, "example.com{Enter}");
    const mistake = "Enter an IP address, or a range such as 192.0.2.0/24.";
    expect(dialog().getByText(mistake)).toHaveRole("alert");
    await user.clear(field);
    await user.type(field, "1.2.3{Enter}"); // only the server refuses it
    await waitFor(() => expect(dialog().getByText(mistake)).toBeVisible());
    await user.clear(field);
    await user.type(field, " 203.0.113.0/24 ");
    await user.selectOptions(dialog().getByLabelText("For how long"), "Permanent");
    await user.click(dialog().getByRole("button", { name: "Block" }));
    await closed();
    expect(await screen.findByText("203.0.113.0/24 is blocked.")).toBeVisible();
    expect(mock.site.blocks).toMatchObject([{ range: "203.0.113.0/24", until: null }]);
  });

  it("can be unblocked", async () => {
    const { user, mock, path } = await openAdmin("/admin/blocks", {
      blocks: [
        { id: "home", range: "198.51.100.24", until: NOW + 7 * DAY },
        { id: "school", range: "2001:db8::/32", until: null },
      ],
    });
    expect(await screen.findByText(/^Blocked until /)).toBeVisible();
    await user.click(row("198.51.100.24").getByRole("link", { name: "Unblock 198.51.100.24" }));
    await screen.findByRole("dialog", { name: "Unblock 198.51.100.24?" });
    expect(path()).toBe("/admin/blocks/remove/home");
    await user.click(dialog().getByRole("button", { name: "Unblock" }));
    await closed();
    await waitFor(() => expect(count("Blocked addresses")).toBe(1));
    expect(mock.site.blocks.map(({ id }) => id)).toEqual(["school"]);
  });
});
