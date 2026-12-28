import { screen, waitFor } from "@testing-library/preact";
import { options as preact } from "preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import { readWindow } from "@/components/panel/window/actions";
import type { MockAlbum } from "../mock/library";
import { choose, closed, dialog, files, names, openPanel } from "./support/panel";

const CAMP: MockAlbum = { id: "camp", name: "Training camp", owner: "issei", files: ["file1"] };
const options = { files: files(60), albums: [CAMP] };

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

/** Clicks as a person does: the browser lets Preact update the page before it calls the next listener of the click. */
function clickAndRender(link: HTMLElement): void {
  const { debounceRendering = queueMicrotask } = preact;
  preact.debounceRendering = (run) => run();
  link.click();
  preact.debounceRendering = debounceRendering;
}

describe("readWindow", () => {
  const read = (...rest: readonly string[]): unknown =>
    readWindow({ rename: "one", new: "none", delete: "any" }, rest);

  it.each([
    [["rename", "a"], { action: "rename", item: "a" }],
    [["rename"], undefined],
    [["new"], { action: "new" }],
    [["new", "a"], undefined],
    [["delete", "a"], { action: "delete", item: "a" }],
    [["delete"], { action: "delete" }],
    [["delete", "a", "b"], undefined],
    [["toString"], undefined],
    [[], undefined],
  ])("reads %o", (rest, opened) => {
    expect(read(...rest)).toEqual(opened);
  });
});

describe("the address of a window", () => {
  it("changes when a window opens and closes, and keeps the page of the list", async () => {
    const { user, path } = await openPanel("/files?page=2", options);
    await choose(user, "photo 51.png", "Rename");
    await screen.findByRole("dialog", { name: "Rename the file" });
    expect(path()).toBe("/files/rename/file51");
    expect(screen.getByText("51 to 60 of 60")).toBeInTheDocument();
    await user.click(dialog().getByRole("button", { name: "Cancel" }));
    await closed();
    expect(path()).toBe("/files");
    expect(screen.getByText("51 to 60 of 60")).toBeVisible();
  });

  it("closes with the Back button", async () => {
    const { user, back, path } = await openPanel("/albums", options);
    await user.click(await screen.findByRole("link", { name: "Create an album" }));
    await screen.findByRole("dialog", { name: "Create an album" });
    expect(path()).toBe("/albums/new");
    back();
    await closed();
    expect(path()).toBe("/albums");
  });

  // The browser gives the focus back to what had it when the window opened.
  it.each([
    ["in the middle of the click", clickAndRender],
    ["after the click", (link: HTMLElement) => link.click()], // with the effects of the menu still to come
  ])("gives the focus back to the row when it opens %s", async (_, click) => {
    await openPanel("/files", options);
    const button = await screen.findByRole("button", { name: "More for photo 1.png" });
    vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (
      this: Element,
    ) {
      return new DOMRect(0, 0, 0, this.matches("[data-scroll]") ? 600 : 0); // the menu has room under its button, so it renders once
    });
    let focused: Element | null = null;
    vi.spyOn(HTMLDialogElement.prototype, "showModal").mockImplementation(() => {
      focused = document.activeElement;
    });
    clickAndRender(button);
    click(screen.getByRole("menuitem", { name: "Rename" }));
    await waitFor(() => expect(focused).toBe(button));
  });

  it.each([
    ["/files/rename/file2", "Rename the file", "/files"],
    ["/files/rename/file60", "Rename the file", "/files"], // on another page of the list
    ["/files/delete/file2", "Delete photo 2.png?", "/files"],
    ["/files/album/file2", "Add 1 file to an album", "/files"],
    ["/albums/new", "Create an album", "/albums"],
    ["/albums/password/camp", "Add a password to Training camp", "/albums"],
    ["/albums/camp/rename", "Rename the album", "/albums/camp"],
    ["/albums/camp/add", "Add files to Training camp", "/albums/camp"],
    ["/albums/camp/take-out/file1", "Take photo 1.png out?", "/albums/camp"],
  ])("opens the window of the link %s", async (address, name, page) => {
    const { user, path } = await openPanel(address, options);
    await screen.findByRole("dialog", { name });
    await user.keyboard("{Escape}");
    if (screen.queryByRole("dialog")) {
      await user.click(dialog().getByRole("button", { name: "Cancel" })); // jsdom has no Escape key for dialogs
    }
    await closed();
    expect(path()).toBe(page);
  });

  it("does the action of a link, then shows the page", async () => {
    const { user, mock, path } = await openPanel("/files/delete/file60", options);
    await screen.findByRole("dialog", { name: "Delete photo 60.png?" });
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    await closed();
    expect(path()).toBe("/files");
    expect(await screen.findByText("1 to 50 of 59")).toBeVisible();
    expect(mock.library.files).toHaveLength(59);
  });

  it("says when the item of a link does not exist", async () => {
    const { user, path } = await openPanel("/files/rename/gone", options);
    await screen.findByRole("dialog", { name: "This link does not work" });
    expect(dialog().getByRole("alert")).toHaveTextContent("Not found.");
    await user.click(dialog().getByRole("button", { name: "Close" }));
    await closed();
    expect(path()).toBe("/files");
  });

  it("shows the list when nothing is chosen for an action", async () => {
    const { path } = await openPanel("/files/delete", options);
    await waitFor(() => expect(path()).toBe("/files"));
    expect(names("Files")).toHaveLength(50);
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });

  it.each(["/files/burn/file1", "/files/rename", "/albums/new/camp", "/albums/camp/burn"])(
    "leads to no page with %s",
    async (address) => {
      await openPanel("/albums", options).then(({ go }) => go(address));
      expect(await screen.findByText("404: there is no page at this address")).toBeVisible();
    },
  );

  it("stays closed when the person leaves before the end of the action", async () => {
    const { user, mock, back, path } = await openPanel("/files", options);
    await choose(user, "photo 1.png", "Delete");
    await screen.findByRole("dialog", { name: "Delete photo 1.png?" });
    const button = dialog().getByRole("button", { name: "Delete" });
    button.click();
    back();
    await waitFor(() => expect(mock.library.files).toHaveLength(59));
    await closed();
    expect(await screen.findByText("1 to 50 of 59")).toBeVisible();
    expect(path()).toBe("/files");
  });
});
