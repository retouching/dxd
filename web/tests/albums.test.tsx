import { screen, waitFor, within } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MockAlbum } from "../mock/library";
import { choose, dialog, files, names, openPanel } from "./support/panel";
import { openSite } from "./support/site";

const CAMP: MockAlbum = {
  id: "camp",
  name: "Training camp",
  owner: "issei",
  files: ["file1", "file2"],
};
const KARAOKE: MockAlbum = {
  id: "karaoke",
  name: "Karaoke",
  owner: "issei",
  password: "sing loud",
  files: ["file3"],
};

const options = { files: files(4), albums: [CAMP, KARAOKE] };

afterEach(() => vi.unstubAllGlobals());

describe("the albums of the panel", () => {
  it("shows the albums, and opens one", async () => {
    const { user } = await openPanel("/albums", options);
    const list = await screen.findByRole("list", { name: "Albums" });
    const [first, second] = within(list).getAllByRole("listitem");
    expect(first).toHaveTextContent("Files: 2");
    expect(first).toHaveTextContent("Who can open: Public");
    expect(second).toHaveTextContent("Who can open: Private");
    await user.click(screen.getByRole("link", { name: "Training camp" }));
    expect(await screen.findByRole("heading", { name: "Training camp" })).toBeVisible();
    expect(names("Files of the album")).toEqual(["photo 1.png", "photo 2.png"]);
  });

  it("creates a private album, then opens it", async () => {
    const { user, mock } = await openPanel("/albums");
    await user.click(await screen.findByRole("link", { name: "Create an album" }));
    await user.click(dialog().getByRole("button", { name: "Create" }));
    expect(dialog().getByLabelText("Name")).toHaveAccessibleDescription("Enter a name.");
    await user.type(dialog().getByLabelText("Name"), "Summer");
    await user.click(dialog().getByRole("checkbox", { name: "Ask for a password to open it" }));
    await user.type(dialog().getByLabelText("Password"), "long enough{Enter}");
    expect(await screen.findByRole("heading", { name: "Summer" })).toBeVisible();
    expect(screen.getByText("0 files, private")).toBeVisible();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({
        path: "/v1/albums",
        body: { name: "Summer", visibility: "private", password: "long enough" },
      }),
    );
  });

  it("creates an album even when the list does not load", async () => {
    const { user } = await openPanel("/albums?page=2", {}, (mock) =>
      mock.failNext(/me\/albums\?page=2/),
    );
    await screen.findByRole("button", { name: "Try again" });
    await user.click(screen.getByRole("link", { name: "Create an album" }));
    expect(await screen.findByRole("dialog", { name: "Create an album" })).toBeVisible();
  });

  it("renames an album, changes who can open it, and deletes it", async () => {
    const { user, mock } = await openPanel("/albums", options);
    await choose(user, "Training camp", "Rename");
    await user.clear(dialog().getByLabelText("Name"));
    await user.type(dialog().getByLabelText("Name"), "Camp{Enter}");
    expect(await screen.findByRole("link", { name: "Camp" })).toBeVisible();

    await choose(user, "Camp", "Add a password");
    await user.type(dialog().getByLabelText("Password"), "long enough{Enter}");
    expect(await screen.findByText("The album is private.")).toBeVisible();
    expect(mock.library.albums[0]?.password).toBe("long enough");

    await choose(user, "Karaoke", "Make public");
    await user.click(dialog().getByRole("button", { name: "Make it public" }));
    expect(await screen.findByText("The album is public.")).toBeVisible();
    expect(mock.library.albums[1]?.password).toBeUndefined();

    await choose(user, "Karaoke", "Delete the album");
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(names("Albums")).toEqual(["Camp"]));
    expect(mock.library.files).toHaveLength(4);
  });
});

describe("the page of an album in the panel", () => {
  it("adds files that were chosen on several pages of the list", async () => {
    const { user, mock } = await openPanel("/albums/camp", {
      files: [...files(60), { id: "doc", name: "notes.pdf", owner: "issei", category: "document" }],
      albums: [CAMP],
    });
    await user.click(await screen.findByRole("link", { name: "Add files" }));
    await user.click(await dialog().findByRole("checkbox", { name: /^photo 3\.png/ }));
    // the last line of a page would stick over the buttons of the window
    expect(dialog().queryByRole("contentinfo")).toBeNull();
    await user.click(dialog().getByRole("button", { name: "Next page" }));
    await user.click(await dialog().findByRole("checkbox", { name: /^photo 60\.png/ }));
    expect(dialog().getByRole("checkbox", { name: /^notes\.pdf/ })).toBeDisabled();
    expect(dialog().getByText("2 chosen")).toBeVisible();
    await user.click(dialog().getByRole("button", { name: "Add" }));
    expect(await screen.findByText("2 files added.")).toBeVisible();
    expect(mock.library.albums[0]?.files).toEqual(["file1", "file2", "file3", "file60"]);
    expect(await screen.findByText("4 files, public")).toBeVisible();
  });

  it("takes a file out", async () => {
    const { user, mock } = await openPanel("/albums/camp", options);
    await choose(user, "photo 1.png", "Take out of the album");
    await user.click(dialog().getByRole("button", { name: "Take it out" }));
    await waitFor(() => expect(names("Files of the album")).toEqual(["photo 2.png"]));
    expect(mock.library.files).toHaveLength(4);
  });

  it("goes back to the list after the deletion of the album", async () => {
    const { user } = await openPanel("/albums/camp", options);
    await user.click(await screen.findByRole("button", { name: "More for the album" }));
    await user.click(screen.getByRole("menuitem", { name: "Delete the album" }));
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    expect(await screen.findByRole("heading", { name: "Albums" })).toBeVisible();
    expect(screen.getByText("The album is deleted.")).toBeVisible();
    await waitFor(() => expect(names("Albums")).toEqual(["Karaoke"]));
  });
});

describe("the link of an album", () => {
  it("shows the files to somebody without an account", async () => {
    openSite("/album/camp", {
      files: [...files(1), ...files(2, { password: "long enough" }).slice(1)],
      albums: [CAMP],
    });
    expect(await screen.findByRole("heading", { name: "Training camp" })).toBeVisible();
    const [open, locked] = within(screen.getByRole("list", { name: "Files" })).getAllByRole("link");
    expect(open).toHaveAttribute("href", "https://files.example.com/file1.png");
    expect(locked).toHaveAttribute("href", "https://private.example.com/file2");
    expect(locked).toHaveTextContent("Private");
  });

  it("asks for the password of a private album", async () => {
    const { user } = openSite("/album/karaoke", options);
    expect(await screen.findByRole("heading", { name: "This album is private" })).toBeVisible();
    await user.type(screen.getByLabelText("Password"), "wrong{Enter}");
    expect(await screen.findByText("This password is wrong.")).toHaveRole("alert");
    await user.clear(screen.getByLabelText("Password"));
    await user.type(screen.getByLabelText("Password"), "sing loud{Enter}");
    expect(await screen.findByRole("heading", { name: "Karaoke" })).toBeVisible();
  });

  it("goes from page to page", async () => {
    const many = files(60);
    const { user } = openSite("/album/camp", {
      files: many,
      albums: [{ ...CAMP, files: many.map(({ id }) => id) }],
    });
    await user.click(await screen.findByRole("button", { name: "Next page" }));
    expect(await screen.findByText("51 to 60 of 60")).toBeVisible();
  });

  it("says that an unknown link leads to no album", async () => {
    openSite("/album/unknown", options);
    expect(await screen.findByRole("heading", { name: "This album does not exist" })).toBeVisible();
    expect(screen.getByRole("link", { name: "Go to the home page" })).toBeVisible();
  });

  it("can ask again when the server does not answer", async () => {
    const { user } = openSite("/album/camp", options, (mock) => mock.failNext(/albums/));
    expect(await screen.findByText(/^The server does not answer/)).toHaveRole("alert");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("heading", { name: "Training camp" })).toBeVisible();
  });
});
