import { screen, waitFor } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MockAccount } from "../mock/accounts";
import type { MockApi } from "../mock/api";
import { confirmAdmin, openAdmin, RIAS } from "./support/admin";
import { choose, closed, dialog, files, ISSEI, names, openPanel, row } from "./support/panel";

const DAY = 86_400;
const NOW = 1_798_329_600; // December 27, 2026

const GASPER: MockAccount = {
  username: "gasper",
  password: "long enough",
  blocked: { until: NOW + 7 * DAY },
  storage_limit: 50_000_000_000,
};
const RAYNARE: MockAccount = {
  username: "raynare",
  password: "long enough",
  banned: { until: null },
};
const ROOT: MockAccount = { username: "sirzechs", password: "long enough", role: "root" };
const accounts = [RIAS, ISSEI, GASPER, RAYNARE, ROOT];

function sent(mock: MockApi): readonly (readonly [string, unknown])[] {
  return mock.requests
    .filter(({ method, path }) => method !== "GET" && path.startsWith("/v1/admin/"))
    .map(({ method, path, body }) => [`${method} ${path.slice("/v1/admin".length)}`, body]);
}

afterEach(() => vi.unstubAllGlobals());

describe("the accounts of the site", () => {
  it("are listed with their state, and searched by username", async () => {
    const { user } = await openAdmin("/admin/accounts", { accounts });
    await screen.findByRole("list", { name: "Accounts" });
    expect(names("Accounts")).toEqual(["rias", "issei", "gasper", "raynare", "sirzechs"]);
    expect(screen.getByText("Uploads blocked until January 3, 2027")).toBeVisible();
    expect(screen.getByText("Banned")).toBeVisible();
    expect(screen.queryByRole("button", { name: "More for rias" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "More for sirzechs" })).not.toBeInTheDocument();
    await user.type(screen.getByRole("searchbox"), "GAS");
    await waitFor(() => expect(names("Accounts")).toEqual(["gasper"]));
  });

  it("are only for admins", async () => {
    await openPanel("/admin/accounts");
    expect(
      await screen.findByRole("heading", { name: "Only admins can open this page" }),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Admin" })).not.toBeInTheDocument();
  });

  it("are created by an admin", async () => {
    const { user, mock, path } = await openAdmin("/admin/accounts");
    await user.click(await screen.findByRole("link", { name: "Create an account" }));
    await screen.findByRole("dialog", { name: "Create an account" });
    expect(path()).toBe("/admin/accounts/new");
    await user.type(dialog().getByLabelText("Username"), "issei");
    await user.type(dialog().getByLabelText("Password"), "long enough");
    await user.type(dialog().getByLabelText("Password again"), "long enough");
    await user.selectOptions(dialog().getByLabelText("Role"), "Admin");
    await user.type(dialog().getByLabelText("Storage"), "a lot{Enter}");
    expect(dialog().getByText("Enter a number such as 50 or 1.5.")).toHaveRole("alert");
    expect(dialog().getByLabelText("Unit of: Storage")).toHaveValue("MB");
    await user.clear(dialog().getByLabelText("Storage"));
    await user.selectOptions(dialog().getByLabelText("Unit of: Storage"), "TB");
    await user.type(dialog().getByLabelText("Storage"), "1.5{Enter}");
    await confirmAdmin(user);
    expect(await screen.findByText("Somebody already has this username.")).toBeVisible();
    await user.clear(dialog().getByLabelText("Username"));
    await user.type(dialog().getByLabelText("Username"), "Kiba{Enter}");
    expect(await screen.findByRole("heading", { name: "Kiba" })).toBeVisible();
    expect(path()).toBe("/admin/accounts/kiba");
    expect(sent(mock).at(-1)?.[1]).toEqual({
      username: "Kiba",
      password: "long enough",
      role: "admin",
      storage_limit: 1_500_000_000_000,
    });
  });
});

describe("the page of an account", () => {
  it("opens from the menu of the list, with the window of the action", async () => {
    const { user, mock, back, path } = await openAdmin("/admin/accounts", { accounts });
    await choose(user, "issei", "Block uploads");
    await screen.findByRole("dialog", { name: "Block the uploads of issei?" });
    expect(path()).toBe("/admin/accounts/issei/block");
    await user.selectOptions(dialog().getByLabelText("For how long"), "Permanent");
    await user.click(dialog().getByRole("button", { name: "Block" }));
    await confirmAdmin(user);
    await closed();
    expect(await screen.findByText("Uploads blocked")).toBeVisible();
    expect(path()).toBe("/admin/accounts/issei");
    expect(sent(mock).at(-1)).toEqual(["PUT /accounts/issei/block", { until: null }]);
    await user.click(row("Uploads").getByRole("link", { name: "Unblock" }));
    await user.click(dialog().getByRole("button", { name: "Allow them" }));
    await closed();
    await waitFor(() => expect(screen.queryByText("Uploads blocked")).not.toBeInTheDocument());
    back();
    expect(await screen.findByRole("heading", { name: "Accounts" })).toBeVisible();
  });

  it("edits the username, the role and the storage", async () => {
    const { user, mock } = await openAdmin("/admin/accounts/gasper/edit", { accounts });
    await screen.findByRole("dialog", { name: "Edit the account" });
    expect(dialog().getByLabelText("Storage")).toHaveValue("50");
    expect(dialog().getByLabelText("Unit of: Storage")).toHaveValue("GB");
    await user.clear(dialog().getByLabelText("Storage"));
    await user.clear(dialog().getByLabelText("Username"));
    await user.type(dialog().getByLabelText("Username"), "Gasper_V{Enter}");
    await confirmAdmin(user);
    expect(await screen.findByRole("heading", { name: "Gasper_V" })).toBeVisible();
    expect(sent(mock).at(-1)).toEqual([
      "PATCH /accounts/gasper",
      { username: "Gasper_V", role: "user", storage_limit: null },
    ]);
  });

  it("shows a reset link once", async () => {
    const { user } = await openAdmin("/admin/accounts/issei/password", { accounts });
    await user.click(await screen.findByRole("button", { name: "Create" }));
    await confirmAdmin(user);
    await screen.findByRole("dialog", { name: "The reset link is ready" });
    await user.click(dialog().getByRole("button", { name: "Copy the link" }));
    expect(await navigator.clipboard.readText()).toMatch(/\/reset#reset-issei$/);
    await user.click(dialog().getByRole("button", { name: "Close" }));
    await closed();
    expect(screen.queryByText(/reset-issei/)).not.toBeInTheDocument();
  });

  it("bans the account and deletes its files", async () => {
    const { user, mock } = await openAdmin("/admin/accounts/issei/ban", {
      accounts,
      files: files(3),
    });
    await screen.findByRole("dialog", { name: "Ban issei?" });
    await user.click(dialog().getByRole("checkbox", { name: "Delete its files too" }));
    await user.click(dialog().getByRole("button", { name: "Ban" }));
    await confirmAdmin(user);
    expect(await screen.findByText(/^Banned until /)).toBeVisible();
    const [line, body] = sent(mock).at(-1) ?? [];
    expect(line).toBe("PUT /accounts/issei/ban");
    expect(body).toEqual({ until: expect.any(Number), delete_files: true });
    expect(mock.library.files).toHaveLength(0);
  });

  it.each([
    ["two-factor", "Remove it", "DELETE /accounts/issei/two-factor"],
    ["passkeys", "Remove them", "DELETE /accounts/issei/passkeys"],
    ["api-key", "Revoke it", "DELETE /accounts/issei/api-key"],
    ["delete-files", "Delete them all", "DELETE /accounts/issei/files"],
    ["unban", "End it", "DELETE /accounts/issei/ban"],
  ])("does the action of the window %s", async (action, button, line) => {
    const { user, mock } = await openAdmin(`/admin/accounts/issei/${action}`, { accounts });
    await user.click(await screen.findByRole("button", { name: button }));
    await confirmAdmin(user);
    await closed();
    expect(sent(mock).at(-1)?.[0]).toBe(line);
  });

  it("goes back to the list after a deletion", async () => {
    const { user, path } = await openAdmin("/admin/accounts/issei/delete", { accounts });
    await user.click(await screen.findByRole("button", { name: "Delete it" }));
    await confirmAdmin(user);
    await screen.findByRole("list", { name: "Accounts" });
    expect(path()).toBe("/admin/accounts");
    expect(names("Accounts")).not.toContain("issei");
  });

  it.each([
    ["sirzechs", /^The root account changes from the command line/],
    ["rias", /^This is your account/],
  ])("changes nothing for %s", async (account, text) => {
    const { path } = await openAdmin(`/admin/accounts/${account}/ban`, { accounts });
    expect(await screen.findByText(text)).toBeVisible();
    await waitFor(() => expect(path()).toBe(`/admin/accounts/${account}`));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it("says when the account does not exist", async () => {
    await openAdmin("/admin/accounts/nobody", { accounts });
    expect(await screen.findByRole("alert")).toHaveTextContent("Account not found.");
    expect(screen.getByRole("heading", { name: "Account" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Back to: Accounts" })).toBeVisible();
  });
});
