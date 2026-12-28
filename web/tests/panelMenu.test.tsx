import { screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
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
    await user.click(screen.getByRole("link", { name: "User" }));
    await screen.findByRole("heading", { name: "Files" });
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
