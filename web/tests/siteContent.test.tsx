import { screen, waitFor, within } from "@testing-library/react";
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
    expect(path()).toBe("/admin/accounts/issei");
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
