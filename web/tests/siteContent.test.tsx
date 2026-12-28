import { screen, waitFor, within } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MockAlbum, MockFile } from "../mock/library";
import { openAdmin } from "./support/admin";
import { choose, closed, dialog } from "./support/panel";

const files: readonly MockFile[] = [
  { id: "photo", name: "photo.png", owner: "issei", category: "image", size: 2_000_000 },
  { id: "report", name: "report.pdf", owner: null, ip: "198.51.100.24", storage: "hdd" },
];
const albums: readonly MockAlbum[] = [
  { id: "trip", name: "Trip", owner: "issei", files: ["photo"] },
  { id: "secret", name: "Secret", owner: "rias", files: [], password: "long enough" },
];

function rows(list: string): readonly (string | null)[] {
  return within(screen.getByRole("list", { name: list }))
    .getAllByRole("listitem")
    .map((item) => item.textContent);
}

afterEach(() => vi.unstubAllGlobals());

describe("the files of everyone", () => {
  it("say who sent them and where they are", async () => {
    const { user, path } = await openAdmin("/admin/files", { files });
    await screen.findByRole("list", { name: "Everyone's files" });
    const [photo, report] = rows("Everyone's files");
    expect(photo).toContain("2 MB, from issei");
    expect(photo).toContain("Storage: ssd");
    expect(report).toContain("From: 198.51.100.24");
    expect(report).toContain("Storage: hdd");
    await user.type(screen.getByRole("searchbox"), "rep");
    await waitFor(() => expect(rows("Everyone's files")).toHaveLength(1));
    await user.clear(screen.getByRole("searchbox"));
    await user.click(await screen.findByRole("link", { name: "issei" }));
    expect(await screen.findByRole("heading", { name: "issei" })).toBeVisible();
    expect(path()).toBe("/admin/accounts/issei/files");
  });

  it("can be deleted", async () => {
    const { user, mock, path } = await openAdmin("/admin/files", { files });
    await choose(user, "photo.png", "Delete");
    await screen.findByRole("dialog", { name: "Delete photo.png?" });
    expect(path()).toBe("/admin/files/delete/photo");
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    await closed();
    await waitFor(() => expect(rows("Everyone's files")).toHaveLength(1));
    expect(path()).toBe("/admin/files");
    expect(screen.getByText("The file is deleted.")).toBeVisible();
    expect(mock.library.files.map(({ id }) => id)).toEqual(["report"]);
  });

  it("have a window that opens with its address, on every page of the list", async () => {
    const { user } = await openAdmin("/admin/files/delete/photo?q=report", { files });
    await screen.findByRole("dialog", { name: "Delete photo.png?" });
    expect(rows("Everyone's files")).toHaveLength(1);
    await user.click(dialog().getByRole("button", { name: "Cancel" }));
    await closed();
  });

  it("count as deleted when somebody else was faster", async () => {
    const { user, mock } = await openAdmin("/admin/files/delete/photo", { files });
    await screen.findByRole("dialog", { name: "Delete photo.png?" });
    mock.library.remove("files", "photo");
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("The file is deleted.")).toBeVisible();
  });
});

describe("the albums of everyone", () => {
  it("say whose they are, and can be deleted", async () => {
    const { user, mock, path } = await openAdmin("/admin/albums", { files, albums });
    await screen.findByRole("list", { name: "Everyone's albums" });
    const [trip, secret] = rows("Everyone's albums");
    expect(trip).toContain("1 file, public, from issei");
    expect(secret).toContain("0 files, private, from rias");
    expect(screen.getByRole("link", { name: "Trip" })).toHaveAttribute(
      "href",
      expect.stringMatching(/\/album\/trip$/),
    );
    await choose(user, "Trip", "Delete");
    expect(path()).toBe("/admin/albums/delete/trip");
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    await closed();
    await waitFor(() => expect(rows("Everyone's albums")).toHaveLength(1));
    expect(mock.library.files).toHaveLength(2);
  });

  it("say when the one of a link is not in the list", async () => {
    const { user, path } = await openAdmin("/admin/albums/delete/nothing", { albums });
    await screen.findByRole("dialog", { name: "This link does not work" });
    expect(screen.getByText("This album is not on this page of the list.")).toBeVisible();
    await user.click(dialog().getByRole("button", { name: "Close" }));
    await closed();
    expect(path()).toBe("/admin/albums");
  });
});

describe("the files and the albums of one account", () => {
  const several: readonly MockFile[] = [
    ...files,
    { id: "clip", name: "clip.mp4", owner: "issei", category: "video", size: 3_000_000 },
    { id: "plan", name: "plan.txt", owner: "rias" },
  ];

  it("are the tabs of its page, with their numbers", async () => {
    const { user, path } = await openAdmin("/admin/accounts/issei", { files: several, albums });
    const tabs = within(await screen.findByRole("navigation", { name: "Pages of the account" }));
    expect(tabs.getByRole("link", { name: "Account" })).toHaveAttribute("aria-current", "page");
    await user.click(tabs.getByRole("link", { name: "Files 2" }));
    await screen.findByRole("list", { name: "issei's files" });
    expect(tabs.getByRole("link", { name: "Files 2" })).toHaveFocus(); // the keyboard keeps its place
    expect(path()).toBe("/admin/accounts/issei/files");
    expect(tabs.getByRole("link", { name: "Account" })).not.toHaveAttribute("aria-current");
    expect(rows("issei's files")).toHaveLength(2);
    expect(rows("issei's files")[0]).toContain("Who can open: Public");
    await user.type(screen.getByRole("searchbox"), "clip");
    await waitFor(() => expect(rows("issei's files")).toHaveLength(1));
    await user.click(tabs.getByRole("link", { name: "Albums 1" }));
    await screen.findByRole("list", { name: "issei's albums" });
    expect(rows("issei's albums")).toHaveLength(1);
    expect(screen.getByRole("searchbox")).toHaveValue("");
  });

  it("can be deleted there, and the numbers follow", async () => {
    const { user, path, mock } = await openAdmin("/admin/accounts/issei/files", {
      files: several,
    });
    await choose(user, "clip.mp4", "Delete");
    await screen.findByRole("dialog", { name: "Delete clip.mp4?" });
    expect(path()).toBe("/admin/accounts/issei/files/delete/clip");
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    await closed();
    expect(await screen.findByRole("link", { name: "Files 1" })).toBeVisible();
    expect(path()).toBe("/admin/accounts/issei/files");
    expect(mock.library.files.map(({ id }) => id)).toEqual(["photo", "report", "plan"]);
  });

  it("have a window that opens with its address", async () => {
    const { user, path } = await openAdmin("/admin/accounts/issei/albums/delete/trip", {
      files,
      albums,
    });
    await screen.findByRole("dialog", { name: "Delete Trip?" });
    await user.click(dialog().getByRole("button", { name: "Cancel" }));
    await closed();
    expect(path()).toBe("/admin/accounts/issei/albums");
  });

  it("say when the account has nothing", async () => {
    await openAdmin("/admin/accounts/rias/files", { files });
    expect(await screen.findByText("This account has no file yet.")).toBeVisible();
  });

  it.each(["files", "albums"] as const)(
    "are reached from the %s of everyone, with a search by username",
    async (kind) => {
      const { user, path, back } = await openAdmin(`/admin/${kind}`, { files: several, albums });
      await user.click(await screen.findByRole("link", { name: "Filter by account" }));
      await screen.findByRole("dialog", { name: `Show the ${kind} of one account` });
      expect(path()).toBe(`/admin/${kind}/account`);
      await user.type(dialog().getByRole("searchbox"), "iss");
      await waitFor(() => expect(dialog().getAllByRole("listitem")).toHaveLength(1));
      await user.click(dialog().getByRole("link", { name: /^issei/ }));
      await screen.findByRole("list", { name: `issei's ${kind}` });
      expect(path()).toBe(`/admin/accounts/issei/${kind}`);
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
      back();
      await screen.findByRole("list", { name: `Everyone's ${kind}` });
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    },
  );
});
