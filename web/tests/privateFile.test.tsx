import { render, screen } from "@testing-library/preact";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { sharedFiles } from "@/api/sharedFiles";
import { HomeLink } from "@/components/homeLink";
import { PrivateFile } from "@/components/private/PrivateFile";
import { readFileId } from "@/library/fileId";
import { chooseMascot } from "@/mascots";
import type { MockApi } from "../mock/api";
import type { MockFile } from "../mock/library";
import { ADDRESS, answerLate, connect, memoryStore } from "./support/site";

const SITE = "https://example.com/host";
const NOTES: MockFile = {
  id: "notes",
  name: "sparring notes.pdf",
  owner: "issei",
  password: "long enough",
  size: 2_104_555,
};

function openFile(
  id: string,
  file = NOTES,
  delay = answerLate,
): { user: UserEvent; mock: MockApi } {
  const { mock } = connect({ files: [file] }, memoryStore(), delay);
  render(
    <HomeLink value={(props) => <a href={SITE} {...props} />}>
      <PrivateFile mascot={chooseMascot("rias")} files={sharedFiles(ADDRESS)} id={id} />
    </HomeLink>,
  );
  return { user: userEvent.setup(), mock };
}

afterEach(() => vi.unstubAllGlobals());

describe("the page of a private file", () => {
  it("describes the file, then asks for its password", async () => {
    openFile("notes");
    expect(await screen.findByRole("heading", { name: "sparring notes.pdf" })).toBeVisible();
    expect(screen.getByText("2.1 MB, application/octet-stream")).toBeVisible();
    expect(screen.getByLabelText("Password")).toHaveFocus();
    expect(screen.queryByRole("link", { name: "Open" })).not.toBeInTheDocument();
    expect(document.title).toBe("sparring notes.pdf");
  });

  it("gives the focus to the password as soon as it appears", async () => {
    const focused = vi.fn<(focused: boolean) => void>();
    const observer = new MutationObserver(() => {
      const field = screen.queryByLabelText("Password");
      if (field) {
        observer.disconnect();
        focused(field === document.activeElement);
      }
    });
    observer.observe(document.body, { childList: true, subtree: true });
    openFile("notes");
    await screen.findByLabelText("Password");
    expect(focused).toHaveBeenCalledExactlyOnceWith(true);
  });

  it("gives the links after the right password", async () => {
    const { user, mock } = openFile("notes");
    await user.click(await screen.findByRole("button", { name: "Unlock" }));
    expect(screen.getByLabelText("Password")).toHaveAccessibleDescription("Enter the password.");

    await user.type(screen.getByLabelText("Password"), "wrong{Enter}");
    expect(await screen.findByText("This password is wrong.")).toBeVisible();
    expect(screen.queryByRole("link", { name: "Open" })).not.toBeInTheDocument();

    await user.clear(screen.getByLabelText("Password"));
    await user.type(screen.getByLabelText("Password"), "long enough{Enter}");
    const open = await screen.findByRole("link", { name: "Open" });
    expect(open).toHaveAttribute("href", "https://files.example.com/notes.pdf?token=example");
    expect(open).toHaveAttribute("target", "_blank");
    expect(open).toHaveAttribute("rel", "noopener");
    expect(screen.getByRole("link", { name: "Download" })).toHaveAttribute(
      "href",
      "https://files.example.com/notes.pdf?token=example&download=1",
    );
    expect(screen.getByText("These links expire 5 minutes after their last use.")).toBeVisible();
    expect(screen.queryByLabelText("Password")).not.toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "sparring notes.pdf" })).toHaveFocus();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({ path: "/v1/files/notes/token", body: { password: "long enough" } }),
    );
  });

  it("only downloads a file that browsers do not show", async () => {
    const { user } = openFile("clip", { ...NOTES, id: "clip", name: "clip.mp4" });
    await user.type(await screen.findByLabelText("Password"), "long enough{Enter}");
    expect(await screen.findByRole("link", { name: "Download" })).toHaveAttribute(
      "href",
      "https://files.example.com/clip.mp4?token=example&download=1",
    );
    expect(screen.getByText("This link expires 5 minutes after its last use.")).toBeVisible();
    expect(screen.queryByRole("link", { name: "Open" })).not.toBeInTheDocument();
  });

  it("gives the links of a file that became public", async () => {
    openFile("notes", { ...NOTES, password: undefined });
    expect(await screen.findByText("This file is public.")).toBeVisible();
    expect(screen.getByRole("link", { name: "Open" })).toHaveAttribute(
      "href",
      "https://files.example.com/notes.pdf",
    );
    expect(screen.getByRole("link", { name: "Download" })).toHaveAttribute(
      "href",
      "https://files.example.com/notes.pdf?download=1",
    );
  });

  it.each(["other", ""])("says that no file has the ID %j", async (id) => {
    openFile(id);
    expect(await screen.findByRole("heading", { name: "This file does not exist" })).toBeVisible();
    for (const name of ["dxd", "Home", "Go to the home page"]) {
      expect(screen.getByRole("link", { name })).toHaveAttribute("href", SITE);
    }
  });

  it("asks the server again after a failure", async () => {
    const delay = vi.fn(() => Promise.resolve()).mockRejectedValueOnce(new TypeError("offline"));
    const { user } = openFile("notes", NOTES, delay);
    expect(await screen.findByRole("alert")).toHaveTextContent("The server does not answer.");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("heading", { name: "sparring notes.pdf" })).toBeVisible();
  });
});

it("reads the ID of the address", () => {
  expect(readFileId("/k2m9x4qd7a")).toBe("k2m9x4qd7a");
  expect(readFileId("/host/p/k2m9x4qd7a")).toBe("k2m9x4qd7a");
  for (const path of ["/", "/p/", "/p/k2m9x4qd7a/", "/p/K2M9", "/p/%zz"]) {
    expect(readFileId(path)).toBe("");
  }
});
