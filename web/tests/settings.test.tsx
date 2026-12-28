import { screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { shareXConfig } from "@/account/sharex";
import type { MockAccount } from "../mock/accounts";
import type { MockApi } from "../mock/api";
import { choose, closed, dialog, files, ISSEI, logIn, openPanel, row } from "./support/panel";

type User = Awaited<ReturnType<typeof openPanel>>["user"];

const PASSKEYS = [
  { id: "laptop", name: "laptop", created_at: 1_798_329_600, last_used_at: 1_798_329_600 },
  { id: "phone", name: "phone", created_at: 1_798_329_600 },
];

function sent(mock: MockApi): readonly string[] {
  return mock.requests
    .filter(({ method, path }) => method !== "GET" && /^\/v1\/(me|auth\/sudo)/.test(path))
    .map(({ method, path }) => `${method} ${path}`);
}

/** Opens the window of a setting. */
async function openSetting(user: User, title: string, button: string): Promise<void> {
  await screen.findByRole("list", { name: "Settings of the account" });
  await user.click(row(title).getByRole("link", { name: button }));
  await screen.findByRole("dialog");
}

/** Answers the question of the site about who is there. */
async function confirm(user: User, secret = "long enough"): Promise<void> {
  const question = within(await screen.findByRole("dialog", { name: "Confirm that it is you" }));
  await user.type(question.getByLabelText(/^(Your password|Code)$/), `${secret}{Enter}`);
}

afterEach(() => vi.unstubAllGlobals());

describe("the page of the account", () => {
  it("changes the password after a confirmation, and asks again after a wrong one", async () => {
    const { user, mock } = await openPanel("/account");
    await openSetting(user, "Password", "Change");
    await user.type(dialog().getByLabelText("Password"), "a new password");
    await user.type(dialog().getByLabelText("Password again"), "a new password{Enter}");
    await confirm(user, "wrong");
    const question = within(screen.getByRole("dialog", { name: "Confirm that it is you" }));
    expect(await question.findByText("This password is wrong.")).toHaveRole("alert");
    await user.clear(question.getByLabelText("Your password"));
    await confirm(user);
    expect(await screen.findByText("Your password is changed.")).toBeVisible();
    await closed();
    expect(screen.getByRole("heading", { name: "Account" })).toHaveFocus();
    expect(sent(mock)).toEqual([
      "POST /v1/me/password",
      "POST /v1/auth/sudo",
      "POST /v1/auth/sudo",
      "POST /v1/me/password",
    ]);
  });

  it("changes nothing without the confirmation", async () => {
    const { user, mock } = await openPanel("/account/delete-files", { files: files(2) });
    await screen.findByRole("dialog", { name: "Delete all your files?" });
    await user.click(dialog().getByRole("button", { name: "Delete them all" }));
    const question = within(await screen.findByRole("dialog", { name: "Confirm that it is you" }));
    await user.click(question.getByRole("button", { name: "Cancel" }));
    expect(
      await screen.findByText("Nothing changed: you did not confirm that it is you."),
    ).toHaveRole("alert");
    expect(mock.library.files).toHaveLength(2);

    await user.click(dialog().getByRole("button", { name: "Delete them all" }));
    await confirm(user);
    expect(await screen.findByText("Your files are being deleted.")).toBeVisible();
    expect(mock.library.files).toEqual([]);
  });

  it("deletes the account and leaves the panel", async () => {
    const { user, path } = await openPanel("/account");
    await openSetting(user, "Delete the account", "Delete");
    await user.click(dialog().getByRole("button", { name: "Delete it" }));
    await confirm(user);
    expect(await screen.findByLabelText("Files to upload")).toBeInTheDocument();
    expect(path()).toBe("/");
    expect(screen.getByRole("link", { name: "Log in" })).toBeVisible();
  });

  it("has only what the root account can change", async () => {
    const root: MockAccount = { ...ISSEI, role: "root", code: "123456" };
    const { path } = await openPanel("/account", { accounts: [root] });
    const list = await screen.findByRole("list", { name: "Settings of the account" });
    expect(within(list).getAllByRole("listitem")).toHaveLength(2);
    expect(screen.getByText(/^This is the root account/)).toBeVisible();
    expect(path()).toBe("/account");
  });
});

describe("two-factor login", () => {
  it("starts with a code of the app, and shows the recovery codes once", async () => {
    const { user } = await openPanel("/account");
    await openSetting(user, "Two-factor login", "Set up");
    await user.click(dialog().getByRole("button", { name: "Start" }));
    await confirm(user);
    await screen.findByRole("dialog", { name: "Add the site to your app" });
    expect(dialog().getByRole("img", { name: "QR code for the app" })).toBeVisible();
    expect(dialog().getByRole("link", { name: "open the app" })).toHaveAttribute(
      "href",
      expect.stringMatching(/^otpauth:\/\/totp\/.+:issei\?/),
    );
    const code = dialog().getByRole("textbox", { name: "Code" });
    await user.type(code, "12{Enter}");
    expect(code).toHaveAccessibleDescription("6 digits Enter the 6 digits.");
    await user.type(code, "0000{Enter}");
    expect(await dialog().findByText(/^This code is wrong/)).toHaveRole("alert");
    await user.clear(code);
    await user.type(code, "123 456{Enter}");

    await screen.findByRole("dialog", { name: "Save your recovery codes" });
    await user.click(dialog().getByRole("button", { name: "Copy the codes" }));
    expect((await navigator.clipboard.readText()).split("\n")).toHaveLength(10);
    await user.click(dialog().getByRole("button", { name: "I saved them" }));
    await closed();
    expect(row("Two-factor login").getByRole("link", { name: "Manage" })).toBeVisible();
  });

  it("stops after a confirmation with a code", async () => {
    const { user } = await openPanel("/account", {
      accounts: [{ ...ISSEI, code: "123456" }],
    });
    await openSetting(user, "Two-factor login", "Manage");
    await user.click(dialog().getByRole("button", { name: "Turn it off" }));
    await user.click(dialog().getByRole("button", { name: "Turn it off" }));
    await confirm(user, "123456");
    expect(await screen.findByText("Two-factor login is off.")).toBeVisible();
    await waitFor(() =>
      expect(row("Two-factor login").getByRole("link", { name: "Set up" })).toBeVisible(),
    );
  });

  it("stays on for an admin, who can only make new recovery codes", async () => {
    const { user } = await openPanel("/account/two-factor", {
      accounts: [{ ...ISSEI, role: "admin", code: "123456" }],
    });
    await screen.findByRole("dialog", { name: "Two-factor login" });
    expect(dialog().queryByRole("button", { name: "Turn it off" })).not.toBeInTheDocument();
    await user.click(dialog().getByRole("button", { name: "New recovery codes" }));
    await user.click(dialog().getByRole("button", { name: "Make them" }));
    await confirm(user, "123456");
    expect(await screen.findByRole("dialog", { name: "Save your recovery codes" })).toBeVisible();
  });
});

describe("an admin without two-factor login", () => {
  it("sets it up before anything else, and keeps the recovery codes on the screen", async () => {
    const { user, mock, go, path } = await logIn({
      accounts: [{ ...ISSEI, role: "admin" }],
      files: files(1),
    });
    await screen.findByRole("heading", { name: "Two-factor login needed" });
    expect(screen.queryByRole("link", { name: /^Albums/ })).not.toBeInTheDocument();
    go("/albums");
    await waitFor(() => expect(path()).toBe("/albums"));
    await user.click(screen.getByRole("link", { name: "Set it up" }));
    await user.click(await screen.findByRole("button", { name: "Start" }));
    await confirm(user);
    expect(path()).toBe("/account/two-factor");
    expect(mock.requests.some(({ path: asked }) => /\/me\/(files|albums)/.test(asked))).toBe(false);
    await user.type(await screen.findByLabelText("Code"), "123456{Enter}");
    await screen.findByRole("dialog", { name: "Save your recovery codes" });
    expect(dialog().getByRole("button", { name: "Copy the codes" })).toBeVisible();
    await user.click(dialog().getByRole("button", { name: "I saved them" }));
    expect(await screen.findByRole("heading", { name: "Albums" })).toBeVisible();
    await closed();
    expect(screen.getByRole("link", { name: /^Files/ })).toBeInTheDocument();
  });

  it("uses the command line for the root account", async () => {
    await logIn({ accounts: [{ ...ISSEI, role: "root" }] });
    expect(await screen.findByText("dxd root totp")).toBeVisible();
    expect(screen.queryByRole("link", { name: "Set it up" })).not.toBeInTheDocument();
  });
});

describe("ShareX", () => {
  it("gets a key and a config, then the same one again, then loses it", async () => {
    const createObjectURL = vi.fn<(blob: Blob) => string>(() => "blob:config");
    vi.stubGlobal("URL", Object.assign(URL, { createObjectURL, revokeObjectURL: vi.fn() }));
    const { user, mock } = await openPanel("/account");
    await openSetting(user, "ShareX", "Set up");
    await user.selectOptions(dialog().getByLabelText("Keep the files for"), "1 day");
    await user.click(dialog().getByRole("checkbox", { name: /^Remove the metadata/ }));
    await user.click(dialog().getByRole("button", { name: "Create a key" }));
    await confirm(user);
    const readConfig = async (): Promise<unknown> => {
      await screen.findByRole("dialog", { name: "Your config is ready" });
      const link = dialog().getByRole("link", { name: "Download the config" });
      expect(link).toHaveAttribute("download", "dxd.sxcu");
      const [blob] = createObjectURL.mock.lastCall ?? [];
      const config: unknown = JSON.parse((await blob?.text()) ?? "");
      await user.click(dialog().getByRole("button", { name: "Close" }));
      await closed();
      return config;
    };
    const config = await readConfig();
    expect(config).toMatchObject({
      RequestURL: "https://api.example.com/v1/uploads",
      Parameters: { duration: "86400", remove_metadata: "true" },
      Headers: { Authorization: expect.stringMatching(/^Bearer dxd_example_/) },
    });

    await openSetting(user, "ShareX", "Manage");
    await user.selectOptions(dialog().getByLabelText("Keep the files for"), "1 day");
    await user.click(dialog().getByRole("checkbox", { name: /^Remove the metadata/ }));
    await user.click(dialog().getByRole("button", { name: "Get the config" }));
    expect(await readConfig()).toEqual(config);
    expect(sent(mock).filter((line) => line.endsWith("/api-key"))).toHaveLength(2);

    await openSetting(user, "ShareX", "Manage");
    await user.click(dialog().getByRole("button", { name: "Revoke the key" }));
    await user.click(dialog().getByRole("button", { name: "Revoke it" }));
    expect(await screen.findByText("The API key is revoked.")).toBeVisible();
    await waitFor(() => expect(row("ShareX").getByRole("link", { name: "Set up" })).toBeVisible());
  });

  it("replaces the key after a question", async () => {
    const created = 1_798_329_600;
    const { user, mock } = await openPanel("/account", {
      accounts: [{ ...ISSEI, api_key: created }],
    });
    await openSetting(user, "ShareX", "Manage");
    await user.click(dialog().getByRole("button", { name: "Replace the key" }));
    await screen.findByRole("dialog", { name: "Replace the API key?" });
    await user.click(dialog().getByRole("button", { name: "Replace it" }));
    await confirm(user);
    await screen.findByRole("dialog", { name: "Your config is ready" });
    expect(dialog().getByText(/^dxd_example_/)).not.toHaveTextContent(`dxd_example_${created}`);
    expect(sent(mock).at(-1)).toBe("POST /v1/me/api-key");
  });

  it("keeps the files when no duration is chosen", () => {
    const key = { key: "dxd_key", url: "https://example.com/api/v1/uploads" };
    const config = JSON.parse(shareXConfig(key, { duration: null, removeMetadata: false }));
    expect(config).toMatchObject({ Parameters: {}, RequestURL: key.url });
  });
});

describe("passkeys", () => {
  class Passkey {
    static parseRequestOptionsFromJSON(options: unknown): unknown {
      return options;
    }
    static parseCreationOptionsFromJSON(options: unknown): unknown {
      return options;
    }
    toJSON(): unknown {
      return { id: "new passkey" };
    }
  }

  function stubPasskeys(create: (options: unknown) => Promise<unknown>): void {
    vi.stubGlobal("PublicKeyCredential", Passkey);
    vi.stubGlobal("navigator", { ...navigator, credentials: { create } });
  }

  const accounts = [{ ...ISSEI, passkeys: PASSKEYS }];

  it("are listed, renamed and removed", async () => {
    const { user } = await openPanel("/account", { accounts });
    expect(await screen.findByText("2: laptop, phone")).toBeVisible();
    await user.click(row("Passkeys").getByRole("link", { name: "Manage" }));
    const list = await screen.findByRole("list", { name: "Passkeys" });
    expect(list).toHaveTextContent("Last used: December 27, 2026");
    expect(list).toHaveTextContent("Last used: never");

    await choose(user, "phone", "Rename");
    await screen.findByRole("dialog", { name: "Rename the passkey" });
    await user.clear(dialog().getByLabelText("Name"));
    await user.type(dialog().getByLabelText("Name"), "tablet{Enter}");
    await confirm(user);
    expect(await screen.findByText("tablet")).toBeVisible();
    await closed();

    await choose(user, "laptop", "Remove");
    await screen.findByRole("dialog", { name: "Remove laptop?" });
    await user.click(dialog().getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(screen.queryByText("laptop")).not.toBeInTheDocument());
  });

  it("are made by the browser, for this site", async () => {
    const create = vi
      .fn<(options: unknown) => Promise<unknown>>()
      .mockRejectedValueOnce(new DOMException("known", "InvalidStateError"))
      .mockRejectedValueOnce(new DOMException("closed", "NotAllowedError"))
      .mockResolvedValue(new Passkey());
    stubPasskeys(create);
    const { user, path } = await openPanel("/account/passkeys", { accounts });
    await user.click(await screen.findByRole("link", { name: "Add a passkey" }));
    await screen.findByRole("dialog", { name: "Add a passkey" });
    expect(path()).toBe("/account/passkeys/new");
    await user.click(dialog().getByRole("button", { name: "Continue" }));
    expect(dialog().getByLabelText("Name")).toHaveAccessibleDescription(
      "Such as laptop or phone Enter a name.",
    );
    await user.type(dialog().getByLabelText("Name"), "key{Enter}");
    await confirm(user);
    expect(
      await dialog().findByText("This device already has a passkey for your account."),
    ).toHaveRole("alert");
    await user.click(dialog().getByRole("button", { name: "Continue" }));
    expect(await dialog().findByText("No passkey was made. Try again.")).toHaveRole("alert");
    await user.click(dialog().getByRole("button", { name: "Continue" }));
    expect(await screen.findByText("The passkey is ready.")).toBeVisible();
    expect(await screen.findByText("key")).toBeVisible();
    expect(create).toHaveBeenLastCalledWith({
      publicKey: expect.objectContaining({
        rp: { id: "localhost", name: "localhost" },
        excludeCredentials: [
          { id: "AAAA", type: "public-key" },
          { id: "AAAA", type: "public-key" },
        ],
      }),
    });
  });

  it("need a browser that can make them", async () => {
    await openPanel("/account/passkeys");
    expect(await screen.findByText("This account has no passkey yet.")).toBeVisible();
    expect(screen.getByText(/^This browser cannot make a passkey/)).toBeVisible();
    expect(screen.queryByRole("link", { name: "Add a passkey" })).not.toBeInTheDocument();
  });

  it("say when the one of a link does not exist", async () => {
    await openPanel("/account/passkeys/remove/gone", { accounts });
    await screen.findByRole("dialog", { name: "This link does not work" });
    expect(dialog().getByRole("alert")).toHaveTextContent("This passkey does not exist.");
  });
});
