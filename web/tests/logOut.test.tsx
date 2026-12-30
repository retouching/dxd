import { screen, waitFor, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MockApi } from "../mock/api";
import { mockConfig } from "../mock/config";
import { openPanel } from "./support/panel";

const pages = { faq: "# Who are you?", privacy: "# What do you keep?" };
const options = { pages, config: mockConfig({ registration_mode: "open", pages: ["faq"] }) };

const siteLinks = (): ReturnType<typeof within> =>
  within(screen.getByRole("navigation", { name: "Site" }));

const entries = (): readonly (string | null)[] =>
  siteLinks()
    .getAllByRole("listitem")
    .map(({ textContent }: HTMLElement) => textContent);

function logouts(mock: MockApi): number {
  return mock.requests.filter(({ path }) => path === "/v1/auth/logout").length;
}

async function logOut(user: UserEvent): Promise<void> {
  await user.click(await screen.findByRole("button", { name: "Log out" }));
  await waitFor(() => expect(siteLinks().getByRole("link", { name: "Log in" })).toHaveFocus());
  expect(screen.queryByRole("button", { name: "Log out" })).not.toBeInTheDocument();
}

/** Logs in, then goes to the home page. */
async function openHome(): ReturnType<typeof openPanel> {
  const site = await openPanel("/files", options);
  await site.user.click(screen.getByRole("link", { name: "Upload files" }));
  await screen.findByRole("link", { name: "Your files" });
  return site;
}

afterEach(() => vi.unstubAllGlobals());

describe("the links of the site", () => {
  it("log out, and stay on the page", async () => {
    const { user, mock, path } = await openHome();
    expect(entries()).toEqual(["Your files", "Log out", "FAQ", "API", "Source code"]);
    await user.click(screen.getByRole("link", { name: "FAQ" }));
    await screen.findByRole("heading", { name: "Who are you?" });
    await logOut(user);
    expect(path()).toBe("/faq");
    expect(screen.getByRole("heading", { name: "Who are you?" })).toBeVisible();
    expect(entries()).toEqual(["Home", "Log in", "Register", "FAQ", "API", "Source code"]);
    expect(logouts(mock)).toBe(1);
  });

  it("close the session for the next pages too", async () => {
    const { user, go, path } = await openHome();
    await logOut(user);
    await user.click(screen.getByRole("link", { name: "API" }));
    expect(await screen.findByRole("link", { name: "Log in to get your API key" })).toBeVisible();
    expect(screen.queryByRole("button", { name: "Log out" })).not.toBeInTheDocument();
    go("/files");
    expect(await screen.findByLabelText("Username")).toBeVisible();
    expect(path()).toBe("/login");
  });

  it("log out once when the button is pressed twice", async () => {
    const { user, mock } = await openHome();
    await user.dblClick(screen.getByRole("button", { name: "Log out" }));
    await siteLinks().findByRole("link", { name: "Log in" });
    expect(logouts(mock)).toBe(1);
  });

  it("log out when the server does not answer", async () => {
    const { user, mock } = await openHome();
    mock.failNext(/logout/);
    await logOut(user);
  });

  it("keep people logged out when an answer about their account comes late", async () => {
    const { user, mock } = await openPanel("/files", options);
    const send = fetch;
    const { promise, resolve: answer } = Promise.withResolvers<void>();
    const asked = vi.fn<() => void>();
    vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
      const response = await send(url, init);
      if (url.endsWith("/v1/me")) {
        asked();
        await promise;
      }
      return response;
    });
    await user.click(screen.getByRole("link", { name: "Upload files" }));
    await waitFor(() => expect(asked).toHaveBeenCalled());
    await logOut(user);
    answer();
    await new Promise((resolve) => setTimeout(resolve, 100)); // time for the late answer to do harm
    expect(entries()).toContain("Log in");
    expect(entries()).not.toContain("Log out");
    expect(logouts(mock)).toBe(1);
  });
});

describe("the home page after a logout", () => {
  it("forgets the files and the options of the account", async () => {
    const { user } = await openHome();
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    await user.selectOptions(screen.getByLabelText("Keep for"), "Permanent");
    await user.upload(screen.getByLabelText("Files to upload"), new File(["content"], "photo.png"));
    await screen.findByRole("button", { name: "Copy link of photo.png" });
    await logOut(user);
    expect(screen.queryByText("photo.png")).not.toBeInTheDocument();
    expect(screen.getByRole("button", { name: /^Options/ })).not.toHaveTextContent("Permanent");
    expect(screen.getByText("250 MB")).toBeVisible();
  });
});
