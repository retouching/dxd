import { screen, waitFor, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { refuse } from "../mock/answer";
import type { MockApi } from "../mock/api";
import { openAdmin } from "./support/admin";
import { openPanel } from "./support/panel";

/** The pages that the menu shows, without their numbers. */
function pages(): readonly (string | undefined)[] {
  return within(screen.getByRole("navigation", { name: "Panel" }))
    .getAllByRole("listitem")
    .map((item) => item.textContent?.replace(/\d+$/, ""));
}

const OWN = ["Files", "Albums", "Account"];

afterEach(() => vi.unstubAllGlobals());

describe("the menu of the panel", () => {
  it("turns between the pages of an admin and the ones for admins", async () => {
    const { user, path } = await openAdmin("/account");
    await waitFor(() => expect(pages()).toEqual(OWN));
    expect(screen.getByRole("link", { name: "User" })).toHaveAttribute("aria-current", "true");
    await user.click(screen.getByRole("link", { name: "Admin" }));
    await screen.findByRole("heading", { name: "Overview" });
    expect(path()).toBe("/admin");
    expect(pages()).toHaveLength(9);
    expect(pages()).not.toContain("Files");
    expect(screen.getByRole("button", { name: "Log out" })).toBeVisible();
    await screen.findByRole("heading", { name: "Files", level: 2 }); // a part of the overview
    await user.click(screen.getByRole("link", { name: "User" }));
    await screen.findByRole("heading", { name: "Files", level: 1 });
    expect(path()).toBe("/files");
    expect(pages()).toEqual(OWN);
  });

  it("stays open on a phone for the pages of the other side, and closes for a page", async () => {
    const { user } = await openAdmin("/files");
    const button = await screen.findByRole("button", { name: "Menu" });
    await user.click(button);
    await user.click(screen.getByRole("link", { name: "Admin" }));
    await screen.findByRole("heading", { name: "Overview" });
    expect(button).toHaveAttribute("aria-expanded", "true");
    await user.click(screen.getByRole("link", { name: "Settings" }));
    await screen.findByRole("heading", { name: "Settings" });
    expect(button).toHaveAttribute("aria-expanded", "false");
  });

  it("has one side for people who are not admins", async () => {
    await openPanel("/files");
    await waitFor(() => expect(pages()).toEqual(OWN));
    expect(screen.queryByRole("link", { name: "Admin" })).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "User" })).not.toBeInTheDocument();
  });
});

describe("the way into the panel", () => {
  const count = (mock: MockApi): number =>
    mock.requests.filter(({ path }) => path === "/v1/me").length;
  const goHome = async (user: UserEvent, mock: MockApi): Promise<HTMLElement> => {
    const before = count(mock);
    await user.click(screen.getByRole("link", { name: "Home" }));
    await waitFor(() => expect(count(mock)).toBe(before + 1)); // it asks who is here, after it shows
    return await screen.findByRole("link", { name: "Your files" });
  };

  it("asks once who is here, and not again for each page", async () => {
    const { user, mock } = await openPanel("/files");
    const link = await goHome(user, mock);
    const before = count(mock);
    await user.click(link);
    await screen.findByRole("heading", { name: "Files" });
    expect(count(mock)).toBe(before + 1);
    await user.click(screen.getByRole("link", { name: /^Albums/ }));
    await screen.findByRole("heading", { name: "Albums" });
    expect(count(mock)).toBe(before + 1);
  });

  it("never opens with an account whose session is over", async () => {
    const { user, mock, path } = await openPanel("/files");
    const link = await goHome(user, mock);
    mock.expireSessions();
    mock.failNext(/refresh/, refuse(401, "refresh_refused", "Log in again"));
    await user.click(link);
    expect(await screen.findByLabelText("Username")).toBeVisible();
    expect(path()).toBe("/login");
  });

  it("says when the server does not answer", async () => {
    const { user, mock } = await openPanel("/files");
    const link = await goHome(user, mock);
    mock.failNext(/v1\/me$/);
    mock.failNext(/v1\/me$/);
    await user.click(link);
    expect(await screen.findByRole("alert")).toHaveTextContent("The server does not answer.");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("heading", { name: "Files" })).toBeVisible();
  });
});
