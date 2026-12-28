import { configure, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { refuse } from "../mock/answer";
import type { MockApi } from "../mock/api";
import { choose, dialog, files, logIn, names, openPanel } from "./support/panel";
import { openSite } from "./support/site";

function sent(mock: MockApi, method: string): readonly string[] {
  return mock.requests
    .filter((request) => request.method === method && request.path.startsWith("/v1/files/"))
    .map(({ path }) => path);
}

async function chooseRows(
  user: Awaited<ReturnType<typeof openPanel>>["user"],
  ...rows: readonly string[]
): Promise<void> {
  for (const row of rows) {
    await user.click(await screen.findByRole("checkbox", { name: `Choose ${row}` }));
  }
}

/** Opens the panel, and makes it ask who is logged in. The question reaches the server when `answer` runs. */
async function openWithLateAnswer(): Promise<
  Awaited<ReturnType<typeof openPanel>> & { answer: () => void }
> {
  const site = await openPanel("/files", { files: files(2) });
  const send = fetch;
  const { promise, resolve: answer } = Promise.withResolvers<void>();
  vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
    if (url.endsWith("/v1/me")) {
      await promise;
    }
    return send(url, init);
  });
  await choose(site.user, "photo 1.png", "Delete");
  await site.user.click(dialog().getByRole("button", { name: "Delete" }));
  await screen.findByText("1 of 1");
  return { ...site, answer };
}

afterEach(() => vi.unstubAllGlobals());

describe("the files of the panel", () => {
  it("shows the files of the account, with what people need to know about each one", async () => {
    const january = Date.UTC(2027, 0, 26, 12) / 1000;
    await openPanel("/files", {
      files: [
        { id: "a", name: "festival.mp4", owner: "issei", size: 184_300_000, expires_at: january },
        { id: "b", name: "notes.pdf", owner: "issei", password: "long enough" },
        { id: "c", name: "secret.png", owner: "rias" },
      ],
    });
    const list = await screen.findByRole("list", { name: "Files" });
    const [first, second] = within(list).getAllByRole("listitem");
    expect(first).toHaveTextContent("festival.mp4");
    expect(first).toHaveTextContent("Size: 184.3 MB");
    expect(first).toHaveTextContent("Who can open: Public");
    expect(first).toHaveTextContent("Online: until January 26, 2027");
    expect(second).toHaveTextContent("Who can open: Private");
    expect(second).toHaveTextContent("Online: permanent");
    expect(names("Files")).toEqual(["festival.mp4", "notes.pdf"]);
    expect(screen.getByRole("link", { name: "festival.mp4" })).toHaveAttribute(
      "href",
      "https://files.example.com/a.mp4",
    );
    expect(screen.getByText("1 to 2 of 2")).toBeVisible();
  });

  it("goes from page to page, and keeps the page in the address", async () => {
    const { user } = await openPanel("/files", { files: files(60) });
    expect(await screen.findByText("1 to 50 of 60")).toBeVisible();
    expect(screen.getByRole("button", { name: "Previous page" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Next page" }));
    expect(await screen.findByText("51 to 60 of 60")).toBeVisible();
    expect(screen.getByRole("button", { name: "Next page" })).toBeDisabled();
  });

  it("opens the page of its address, and leads out of a page without files", async () => {
    const { user } = await openPanel("/files?page=4", { files: files(60) });
    await user.click(await screen.findByRole("button", { name: "Go to the last page" }));
    expect(await screen.findByText("51 to 60 of 60")).toBeVisible();
  });

  it("searches while people type, from the first page", async () => {
    const { user, mock } = await openPanel("/files?page=2", { files: files(60) });
    await screen.findByText("51 to 60 of 60");
    await user.type(screen.getByRole("searchbox", { name: "Search by name" }), "photo 60");
    expect(await screen.findByText("1 of 1")).toBeVisible();
    expect(names("Files")).toEqual(["photo 60.png"]);
    const searches = mock.requests.filter(({ path }) => path.includes("q="));
    expect(searches.map(({ path }) => path)).toEqual(["/v1/me/files?page=1&q=photo+60"]);

    await user.clear(screen.getByRole("searchbox"));
    expect(await screen.findByText("1 to 50 of 60")).toBeVisible();
  });

  it("says when nothing has the words of the search, or when there is no file", async () => {
    const { user } = await openPanel("/files");
    expect(await screen.findByText("This account has no file yet.")).toBeVisible();
    await user.type(screen.getByRole("searchbox"), "cat");
    expect(await screen.findByText("No file has “cat” in its name.")).toBeVisible();
  });

  it("can ask again when the server does not answer", async () => {
    const { user } = await openPanel("/files?page=2", { files: files(60) }, (mock) =>
      mock.failNext(/me\/files\?page=2/),
    );
    expect(await screen.findByText(/^The server does not answer/)).toHaveRole("alert");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("51 to 60 of 60")).toBeVisible();
  });

  it("copies the link of a file", async () => {
    const { user } = await openPanel("/files", { files: files(1) });
    await user.click(await screen.findByRole("button", { name: "Copy the link of photo 1.png" }));
    expect(await navigator.clipboard.readText()).toBe("https://files.example.com/file1.png");
    expect(await screen.findByText("Link copied")).toBeInTheDocument();
  });
});

describe("the menu of a file", () => {
  it("renames the file", async () => {
    const { user, mock } = await openPanel("/files", { files: files(2) });
    await choose(user, "photo 1.png", "Rename");
    const field = dialog().getByLabelText("Name");
    expect(field).toHaveValue("photo 1.png");
    await user.clear(field);
    await user.type(field, "a/b{Enter}");
    expect(field).toHaveAccessibleDescription("A name cannot have / or \\ in it.");
    await user.clear(field);
    await user.type(field, "cat.png{Enter}");
    expect(await screen.findByRole("link", { name: "cat.png" })).toBeVisible();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(screen.getByText("The file has its new name.")).toBeVisible();
    expect(screen.getByRole("heading", { name: "Files" })).toHaveFocus();
    expect(sent(mock, "PATCH")).toEqual(["/v1/files/file1"]);
  });

  it("adds a password, then removes it with the same one", async () => {
    const { user } = await openPanel("/files", { files: files(1) });
    await choose(user, "photo 1.png", "Add a password");
    await user.type(dialog().getByLabelText("Password"), "short{Enter}");
    expect(dialog().getByLabelText("Password")).toHaveAccessibleDescription(
      "At least 8 characters Use at least 8 characters.",
    );
    await user.type(dialog().getByLabelText("Password"), " but longer{Enter}");
    expect(await screen.findByText("Private")).toBeVisible();

    await choose(user, "photo 1.png", "Make public");
    await user.type(dialog().getByLabelText("Password"), "wrong{Enter}");
    expect(await dialog().findByText("This password is wrong.")).toHaveRole("alert");
    await user.clear(dialog().getByLabelText("Password"));
    await user.type(dialog().getByLabelText("Password"), "short but longer{Enter}");
    expect(await screen.findByText("Public")).toBeVisible();
  });

  it("deletes the file after a question", async () => {
    const { user, mock } = await openPanel("/files", { files: files(2) });
    await choose(user, "photo 1.png", "Delete");
    expect(screen.getByRole("dialog", { name: "Delete photo 1.png?" })).toBeVisible();
    expect(dialog().getByRole("button", { name: "Cancel" })).toHaveFocus();
    await user.click(dialog().getByRole("button", { name: "Cancel" }));
    expect(sent(mock, "DELETE")).toEqual([]);

    await choose(user, "photo 1.png", "Delete");
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("1 file is deleted.")).toBeVisible();
    await waitFor(() => expect(names("Files")).toEqual(["photo 2.png"]));
  });

  it("works with the keyboard", async () => {
    const { user } = await openPanel("/files", { files: files(1) });
    const button = await screen.findByRole("button", { name: "More for photo 1.png" });
    button.focus();
    await user.keyboard("{Enter}");
    expect(screen.getByRole("menuitem", { name: "Add to an album" })).toHaveFocus();
    await user.keyboard("{ArrowUp}");
    expect(screen.getByRole("menuitem", { name: "Delete" })).toHaveFocus();
    await user.keyboard("{ArrowDown}{ArrowDown}");
    expect(screen.getByRole("menuitem", { name: "Rename" })).toHaveFocus();
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("menu")).not.toBeInTheDocument();
    expect(button).toHaveFocus();
  });
});

describe("a selection of files", () => {
  it("deletes the chosen files one after the other", async () => {
    const { user, mock } = await openPanel("/files", { files: files(4) });
    await chooseRows(user, "photo 1.png", "photo 3.png");
    expect(screen.getByText("2 chosen", { selector: "p" })).toBeVisible();
    const [button] = screen.getAllByRole("button", { name: "Delete" });
    await user.click(button ?? document.body);
    expect(screen.getByRole("dialog", { name: "Delete 2 files?" })).toBeVisible();
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    expect(await screen.findByText("2 files are deleted.")).toBeVisible();
    await waitFor(() => expect(names("Files")).toEqual(["photo 2.png", "photo 4.png"]));
    expect(sent(mock, "DELETE")).toEqual(["/v1/files/file1", "/v1/files/file3"]);
    expect(screen.queryByText(/chosen/)).not.toBeInTheDocument();
  });

  it("goes on after a failure, without the files that are already gone", async () => {
    const { user, mock } = await openPanel("/files", { files: files(3) }, (api) =>
      api.failNext(/DELETE .*file2/),
    );
    await user.click(
      await screen.findByRole("checkbox", { name: "Choose every item of this page" }),
    );
    await user.click(screen.getAllByRole("button", { name: "Delete" })[0] ?? document.body);
    await user.click(dialog().getByRole("button", { name: "Delete" }));
    expect(await dialog().findByText(/^The server does not answer/)).toBeVisible();
    await user.click(dialog().getByRole("button", { name: "Delete the rest" }));
    expect(await screen.findByText("3 files are deleted.")).toBeVisible();
    expect(sent(mock, "DELETE")).toEqual([
      "/v1/files/file1",
      "/v1/files/file2",
      "/v1/files/file2",
      "/v1/files/file3",
    ]);
  });

  it("starts again without any file on another page", async () => {
    const { user } = await openPanel("/files", { files: files(60) });
    await chooseRows(user, "photo 1.png");
    await user.click(screen.getByRole("button", { name: "Next page" }));
    await screen.findByText("51 to 60 of 60");
    expect(screen.queryByText(/chosen/)).not.toBeInTheDocument();
  });

  it("adds the images to an album, and says which files stay out", async () => {
    const { user, mock } = await openPanel("/files", {
      files: [...files(2), { id: "doc", name: "notes.pdf", owner: "issei", category: "document" }],
      albums: [{ id: "camp", name: "Training camp", owner: "issei", files: [] }],
    });
    await chooseRows(user, "photo 1.png", "photo 2.png", "notes.pdf");
    await user.click(
      screen.getAllByRole("button", { name: "Add to an album" })[0] ?? document.body,
    );
    expect(screen.getByRole("dialog", { name: "Add 2 files to an album" })).toHaveTextContent(
      "Albums only take images, videos and sounds. 1 chosen file will not be added.",
    );
    await user.click(await dialog().findByRole("button", { name: /^Training camp/ }));
    expect(await screen.findByText("2 files added to Training camp.")).toBeVisible();
    expect(mock.library.albums[0]?.files).toEqual(["file1", "file2"]);
  });

  it("creates the album when it does not exist yet", async () => {
    const { user, mock } = await openPanel("/files", { files: files(1) });
    await choose(user, "photo 1.png", "Add to an album");
    await user.click(await dialog().findByRole("button", { name: "Create an album" }));
    await user.type(dialog().getByLabelText("Name"), "Summer{Enter}");
    expect(await screen.findByText("1 file added to Summer.")).toBeVisible();
    expect(mock.library.albums).toEqual([
      expect.objectContaining({ name: "Summer", files: ["file1"] }),
    ]);
  });
});

describe("the panel", () => {
  it("sends people who are not logged in to the login page", async () => {
    openSite("/files");
    expect(await screen.findByLabelText("Username")).toBeVisible();
  });

  it("says how much storage the account uses, and how many items its lists have", async () => {
    await openPanel("/files", {
      accounts: [{ username: "issei", password: "long enough", storage_limit: 10_000_000 }],
      files: files(3, { size: 1_000_000 }),
      albums: [{ id: "camp", name: "Training camp", owner: "issei", files: [] }],
    });
    const menu = within(screen.getByRole("navigation", { name: "Panel" }));
    expect(menu.getByText("3 MB of 10 MB")).toBeVisible();
    expect(await menu.findByRole("link", { name: "Files 3" })).toHaveAttribute(
      "aria-current",
      "page",
    );
    expect(menu.getByRole("link", { name: "Albums 1" })).toBeVisible();
  });

  it("scrolls the page with the keys of the keyboard when the focus is in the menu", async () => {
    const scrollBy = vi.spyOn(Element.prototype, "scrollBy");
    const { user } = await openPanel("/files", { files: files(60) });
    await screen.findByText("1 to 50 of 60");
    screen.getByRole("link", { name: /^Albums/ }).focus();
    await user.keyboard("{ArrowDown}");
    expect(scrollBy).toHaveBeenLastCalledWith({ top: 40 });
    await user.keyboard("{Control>}{ArrowDown}{/Control}");
    await user.type(screen.getByRole("searchbox"), "{ArrowDown}");
    expect(scrollBy).toHaveBeenCalledTimes(1);
  });

  it("starts each page of a list at its top", async () => {
    const { user } = await openPanel("/files", { files: files(60) });
    const area = (): Element | null =>
      screen.getByRole("list", { name: "Files" }).closest("[data-scroll]");
    await screen.findByText("1 to 50 of 60");
    const first = area();
    await user.click(screen.getByRole("button", { name: "Next page" }));
    await screen.findByText("51 to 60 of 60");
    expect(area()).not.toBe(first);
  });

  it("logs out", async () => {
    const { user } = await openPanel("/files");
    await user.click(screen.getByRole("button", { name: "Log out" }));
    expect(await screen.findByLabelText("Username")).toBeVisible();
  });

  it("goes to the login page when the session is over", async () => {
    const { user } = await openPanel("/files", { files: files(60) }, (mock) => {
      mock.failNext(/me\/files\?page=2/, refuse(401, "unauthenticated", "Invalid session"));
      mock.failNext(/refresh/, refuse(401, "refresh_refused", "Log in again"));
    });
    await user.click(await screen.findByRole("button", { name: "Next page" }));
    expect(await screen.findByText("Your session ended. Log in again.")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Try again" }));
    await user.type(await screen.findByLabelText("Username"), "issei");
    await user.type(screen.getByLabelText("Password"), "long enough{Enter}");
    expect(await screen.findByText("51 to 60 of 60")).toBeVisible();
  });

  it("opens the page of the address after the login", async () => {
    const { path, back } = await logIn(
      { files: files(3) },
      "/files/rename/file2?q=photo&mascot=asia",
    );
    expect(await screen.findByRole("dialog", { name: "Rename the file" })).toBeVisible();
    expect(dialog().getByLabelText("Name")).toHaveValue("photo 2.png");
    expect(screen.getByRole("searchbox")).toHaveValue("photo");
    expect(path()).toBe("/files/rename/file2");
    back(); // the login page has left the history
    expect(path()).toBe("/files/rename/file2");
  });

  it("opens the page of the address in development too, where React runs each effect twice", async () => {
    configure({ reactStrictMode: true });
    onTestFinished(() => configure({ reactStrictMode: false }));
    const { path } = await logIn({}, "/albums");
    expect(await screen.findByRole("heading", { name: "Albums" })).toBeVisible();
    expect(path()).toBe("/albums");
  });

  it("opens the files after a login that follows a logout", async () => {
    const { user, path } = await openPanel("/albums");
    await user.click(screen.getByRole("button", { name: "Log out" }));
    await user.type(await screen.findByLabelText("Username"), "issei");
    await user.type(screen.getByLabelText("Password"), "long enough{Enter}");
    expect(await screen.findByRole("heading", { name: "Files" })).toBeVisible();
    expect(path()).toBe("/files");
  });

  it("opens the files after a login, even when an answer about the session before it came late", async () => {
    const { user, mock, path, answer } = await openWithLateAnswer();
    await user.click(screen.getByRole("button", { name: "Log out" }));
    const username = await screen.findByLabelText("Username");
    mock.expireSessions();
    answer();
    await user.type(username, "issei");
    await user.type(screen.getByLabelText("Password"), "long enough{Enter}");
    expect(await screen.findByRole("heading", { name: "Files" })).toBeVisible();
    expect(path()).toBe("/files");
  });

  it("lets people stay on the page that they opened before the end of the session", async () => {
    const { user, mock, path, answer } = await openWithLateAnswer();
    await user.click(screen.getByRole("link", { name: "Upload files" }));
    await screen.findByLabelText("Files to upload");
    mock.expireSessions();
    mock.failNext(/refresh/, refuse(401, "refresh_refused", "Log in again"));
    answer();
    expect(await screen.findByRole("link", { name: "Log in" })).toBeVisible();
    expect(path()).toBe("/");
  });

  it("shows a file that was just uploaded", async () => {
    const { user } = await openPanel("/files");
    await user.click(screen.getByRole("link", { name: "Upload files" }));
    await user.upload(
      await screen.findByLabelText("Files to upload"),
      new File(["content"], "photo.png"),
    );
    await screen.findByRole("button", { name: "Copy link of photo.png" });
    await user.click(screen.getByRole("link", { name: "Your files" }));
    expect(await screen.findByRole("link", { name: "photo.png" })).toBeVisible();
  });
});
