import { screen, waitFor, within } from "@testing-library/preact";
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
    expect(await screen.findByText(/^The server does not answer\./)).toHaveRole("alert");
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
    await user.click(screen.getByRole("link", { name: "Home" }));
    const links = within(await screen.findByRole("navigation", { name: "Site" }));
    expect(await links.findByRole("link", { name: "FAQ" })).toBeVisible();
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

const TYPES = "Files that nobody can upload";

function badges(): (string | null)[] {
  const list = within(screen.getByRole("list", { name: TYPES }));
  return list.queryAllByRole("button").map(({ textContent }) => textContent);
}

describe("the settings of the site", () => {
  it("only send what changed, and show what the server made of it", async () => {
    const { user, mock } = await openAdmin("/admin/settings", {
      settings: {
        user_storage: 50_000_000_000,
        admin_max_size: 5_368_709_120,
        blocked_types: ["exe", "image/png"],
      },
    });
    await user.selectOptions(await screen.findByLabelText("Registration"), "Closed");
    const users = within(screen.getByRole("group", { name: "Users" }));
    await user.clear(users.getByLabelText("Storage of each user"));
    await user.click(users.getByRole("checkbox", { name: "Users can keep permanent files" }));
    await user.type(screen.getByRole("textbox", { name: TYPES }), ".APK");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByText("The settings are saved.")).toBeVisible();
    expect(sent(mock)).toEqual([
      [
        "PATCH /settings",
        {
          registration_mode: "disabled",
          user_permanent_files: false,
          user_storage: null,
          blocked_types: ["exe", "image/png", "apk"],
        },
      ],
    ]);
    expect(badges()).toEqual(["apk", "exe", "image/png"]);
    expect(screen.queryByText("Not saved yet")).not.toBeInTheDocument();
    await user.click(screen.getByRole("link", { name: /^Invites/ }));
    expect(await screen.findByText(/registration is closed/i)).toBeVisible();
  });

  it("have a badge for each type of file that nobody can upload", async () => {
    const { user, mock } = await openAdmin("/admin/settings", {
      settings: { blocked_types: ["application/x-elf", "bat", "cmd", "exe"] },
    });
    const field = await screen.findByRole("textbox", { name: TYPES });
    expect(badges()).toEqual(["bat", "cmd", "exe", "application/x-elf"]);

    await user.type(field, "sh,.EXE{Enter}");
    await user.paste("apk, image/PNG");
    expect(badges().slice(4)).toEqual(["sh", "apk", "image/png"]);
    expect(field).toHaveValue("");
    expect(screen.getByText("Added: apk, image/png")).toHaveRole("status");

    await user.click(screen.getByRole("button", { name: "Remove bat" }));
    expect(screen.getByRole("button", { name: "Remove cmd" })).toHaveFocus();
    await user.click(screen.getByRole("button", { name: "Remove image/png" }));
    expect(screen.getByRole("button", { name: "Remove apk" })).toHaveFocus();
    await user.type(field, "{Backspace}");
    expect(badges()).toEqual(["cmd", "exe", "application/x-elf", "sh"]);
    expect(sent(mock)).toEqual([]); // the Enter key only added a type
    expect(screen.getByText("Not saved yet")).toBeVisible();
  });

  it("empty the field after a comma alone", async () => {
    const { user } = await openAdmin("/admin/settings", { settings: { blocked_types: [] } });
    const field = await screen.findByRole("textbox", { name: TYPES });
    await user.type(field, ", ");
    expect(field).toHaveValue("");
    expect(badges()).toEqual([]);
    expect(field).toBeValid();
  });

  it("keep the text that is not a type of file, and say why", async () => {
    const { user, mock } = await openAdmin("/admin/settings", { settings: { blocked_types: [] } });
    const field = await screen.findByRole("textbox", { name: TYPES });
    await user.type(field, "ex;e");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(field).toHaveValue("ex;e");
    expect(field).toHaveFocus();
    expect(field).toHaveAccessibleDescription(
      /Enter an extension such as exe, or a type such as image/,
    );
    expect(sent(mock)).toEqual([]);
    await user.type(field, "{Backspace}{Backspace}e{Enter}");
    expect(badges()).toEqual(["exe"]);
    expect(field).toBeValid();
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
