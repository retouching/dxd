import { screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { SiteStorage } from "@/admin/site";
import type { MockApi } from "../mock/api";
import { mockConfig } from "../mock/config";
import { openAdmin } from "./support/admin";
import { closed, dialog, row } from "./support/panel";

afterEach(() => vi.unstubAllGlobals());

/** The changes that the panel asked for. */
function sent(mock: MockApi): readonly (readonly [string, unknown])[] {
  return mock.requests
    .filter(({ method, path }) => method !== "GET" && path.startsWith("/v1/admin"))
    .map(({ method, path, body }) => [`${method} ${path.replace("/v1/admin", "")}`, body]);
}

describe("the storages of the site", () => {
  const storages: readonly SiteStorage[] = [
    { name: "ssd", enabled: true, used: 5e9, disk_free: 2e9, disk_total: 8e9 },
    { name: "usb", enabled: false, used: 0, disk_free: null, disk_total: null },
  ];

  it("are turned off and on", async () => {
    const { user, mock } = await openAdmin("/admin/storages", { storages });
    await user.click(await screen.findByRole("button", { name: "Turn off: ssd" }));
    expect(await screen.findByText("ssd takes no new file.")).toBeVisible();
    expect(await screen.findByText("Every storage is off, so nobody can upload.")).toHaveRole(
      "alert",
    );
    expect(row("ssd").getByText(/^Off, with 5 GB of files. 2 GB free of 8 GB/)).toBeVisible();
    expect(row("usb").getByText(/Its disk does not answer/)).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Turn on: usb" }));
    expect(await screen.findByText("usb takes new files.")).toBeVisible();
    await waitFor(() => expect(screen.queryByText(/Every storage is off/)).not.toBeInTheDocument());
    expect(sent(mock)).toEqual([
      ["PATCH /storages/ssd", { enabled: false }],
      ["PATCH /storages/usb", { enabled: true }],
    ]);
  });

  it("say when a change did not work", async () => {
    const { user, mock } = await openAdmin("/admin/storages", { storages });
    mock.failNext(/PATCH/);
    await user.click(await screen.findByRole("button", { name: "Turn off: ssd" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("The server does not answer.");
    expect(screen.getByRole("button", { name: "Turn off: ssd" })).toHaveFocus();
  });
});

describe("the editor of a page", () => {
  const options = {
    config: mockConfig({ pages: ["privacy"] }),
    pages: { privacy: "No trackers." },
  };

  it("puts a page online", async () => {
    const { user, mock, path } = await openAdmin("/admin/pages", options);
    expect(await screen.findByText(/^Online, changed on/)).toBeVisible();
    expect(row("FAQ").getByText("Hidden, without text")).toBeVisible();
    await user.click(screen.getByRole("link", { name: "Edit: FAQ" }));
    expect(await screen.findByRole("heading", { name: "FAQ" })).toBeVisible();
    expect(path()).toBe("/admin/pages/faq");
    expect(screen.queryByRole("link", { name: "Open the page" })).not.toBeInTheDocument();
    await user.click(screen.getByRole("checkbox", { name: /^Online/ }));
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(screen.getByText("Write a text before the page goes online.")).toHaveRole("alert");
    expect(screen.getByLabelText("Text")).toHaveFocus();
    await user.keyboard("# Who are you?");
    expect(screen.getByText("Not saved yet")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("FAQ is online.")).toBeVisible();
    expect(screen.queryByText("Not saved yet")).not.toBeInTheDocument();
    expect(screen.getByRole("link", { name: "Open the page" })).toHaveAttribute("href", "/faq");
    expect(sent(mock)).toEqual([["PUT /pages/faq", { content: "# Who are you?", enabled: true }]]);
    await user.click(screen.getByRole("link", { name: "dxd.moe, upload files" }));
    const links = within(await screen.findByRole("navigation", { name: "Site" }));
    expect(links.getByRole("link", { name: "FAQ" })).toBeVisible();
  });

  it("asks before it loses a text", async () => {
    const { user, mock, path } = await openAdmin("/admin/pages/privacy", options);
    await user.type(await screen.findByLabelText("Text"), " No ads.");
    await user.click(screen.getByRole("link", { name: "Back to: Pages" }));
    await screen.findByRole("dialog", { name: "Leave without saving?" });
    await user.click(dialog().getByRole("button", { name: "Cancel" }));
    await closed();
    expect(path()).toBe("/admin/pages/privacy");
    expect(screen.getByLabelText("Text")).toHaveValue("No trackers. No ads.");
    await user.click(screen.getByRole("link", { name: "Back to: Pages" }));
    await user.click(await screen.findByRole("button", { name: "Leave" }));
    expect(await screen.findByRole("heading", { name: "Pages" })).toBeVisible();
    expect(sent(mock)).toEqual([]);
  });

  it("keeps the text when the server refuses it", async () => {
    const { user, mock } = await openAdmin("/admin/pages/privacy", options);
    await user.type(await screen.findByLabelText("Text"), "!");
    mock.failNext(/PUT/);
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText(/^The server does not answer/)).toHaveRole("alert");
    expect(screen.getByLabelText("Text")).toHaveValue("No trackers.!");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("Privacy is online.")).toBeVisible();
  });

  it("says when the page does not exist", async () => {
    await openAdmin("/admin/pages/about", options);
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "This site has no page with this name.",
    );
  });
});

describe("the settings of the site", () => {
  it("only send what changed, and show what the server made of it", async () => {
    const { user, mock } = await openAdmin("/admin/settings", {
      settings: { user_storage: 50_000_000_000, admin_max_size: 5_368_709_120 },
    });
    await user.selectOptions(await screen.findByLabelText("Registration"), "Closed");
    const users = within(screen.getByRole("group", { name: "Users" }));
    await user.clear(users.getByLabelText("Storage of each user"));
    await user.click(users.getByRole("checkbox", { name: "Users can keep permanent files" }));
    const types = screen.getByLabelText("Files that nobody can upload");
    await user.clear(types);
    await user.type(types, ".EXE, apk image/PNG");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("The settings are saved.")).toBeVisible();
    expect(sent(mock)).toEqual([
      [
        "PATCH /settings",
        {
          registration_mode: "disabled",
          user_permanent_files: false,
          user_storage: null,
          blocked_types: [".EXE", "apk", "image/PNG"],
        },
      ],
    ]);
    expect(types).toHaveValue("apk, exe, image/png");
    expect(screen.queryByText("Not saved yet")).not.toBeInTheDocument();
    await user.click(screen.getByRole("link", { name: /^Invites/ }));
    expect(await screen.findByText(/registration is closed/i)).toBeVisible();
  });

  it("say what is wrong next to each field", async () => {
    const { user, mock } = await openAdmin("/admin/settings");
    const visitors = within(
      await screen.findByRole("group", { name: "Uploads without an account" }),
    );
    const [size, days] = ["Largest file", "Longest duration"].map((label) =>
      visitors.getByLabelText(label),
    );
    await user.type(size ?? document.body, "x");
    await user.type(days ?? document.body, "0");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(visitors.getByText("Enter a number such as 50 or 1.5.")).toHaveRole("alert");
    expect(visitors.getByText("Enter a whole number from 1 to 7.")).toHaveRole("alert");
    expect(size).toHaveFocus();
    expect(sent(mock)).toEqual([]);
    await user.type(size ?? document.body, "{Backspace}");
    expect(visitors.queryByText("Enter a number such as 50 or 1.5.")).not.toBeInTheDocument();
    expect(size).toBeValid();
    expect(days).toBeInvalid();
  });
});
