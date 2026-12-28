import { cleanup, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Page } from "@/components/Page";
import { WithSite } from "@/components/WithSite";
import { chooseMascot } from "@/mascots";
import type { SiteConfig } from "@/upload/types";
import { mockConfig } from "../mock/config";
import { connect, openSite, showPage } from "./support/site";

const file = new File(["content"], "photo.png");

describe("the site and the API", () => {
  it("shows the mascot at once, then the page with its settings", async () => {
    const { api } = connect();
    const answer = Promise.withResolvers<SiteConfig>();
    await showPage(
      <WithSite
        api={{ ...api, config: () => answer.promise }}
        frame={(message, loading) => (
          <Page mascot={chooseMascot("rias")} busy={loading} label="Upload">
            {message}
          </Page>
        )}
      >
        {({ config: { pages } }) => <p>The pages are {pages.join(", ")}</p>}
      </WithSite>,
    );
    expect(screen.getByRole("status")).toHaveTextContent("Loading…");
    expect(screen.getByRole("img", { name: "Rias Gremory in a magic circle" })).toBeVisible();
    expect(screen.queryByRole("navigation")).not.toBeInTheDocument();
    answer.resolve(mockConfig());
    expect(await screen.findByText("The pages are faq, privacy, terms")).toBeVisible();
  });

  it("shows the next page at once, with what the last one learned", async () => {
    const { mock, go, back } = openSite("/");
    await screen.findByRole("button", { name: /^Choose files/ });
    const requests = mock.requests.length;
    go("/login");
    expect(await screen.findByLabelText("Username")).toBeVisible();
    mock.failNext(/config|me$/);
    back();
    expect(await screen.findByRole("button", { name: /^Choose files/ })).toBeVisible();
    expect(screen.queryByText("Loading…")).not.toBeInTheDocument();
    expect(mock.requests).toHaveLength(requests); // nobody is logged in, and the settings are known
  });

  it("can ask again when the server does not answer", async () => {
    const { user } = openSite("/", {}, (mock) => mock.failNext(/config/));
    expect(await screen.findByRole("alert")).toHaveTextContent("The server does not answer.");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByRole("button", { name: /^Choose files/ })).toBeVisible();
  });

  it.each(["/login", "/register", "/reset#code", "/faq", "/album/nothing", "/files"])(
    "leads home from %s, with its name and with a button",
    async (address) => {
      for (const name of ["dxd.moe", "Home"]) {
        const { user, path } = openSite(address, { accounts: [], pages: { faq: "# Hello" } });
        await screen.findAllByRole("link", { name });
        await waitFor(() => expect(screen.queryByText("Loading…")).not.toBeInTheDocument());
        const [link] = screen.getAllByRole("link", { name });
        await user.click(link ?? document.body);
        expect(path()).toBe("/");
        expect(await screen.findByRole("button", { name: /^Choose files/ })).toBeVisible();
        cleanup();
      }
    },
  );

  it("uploads a file, then deletes it with its link", async () => {
    const { user, go } = openSite("/");
    await user.upload(await screen.findByLabelText("Files to upload"), file);
    const deletion = await screen.findByRole("link", { name: "Delete file photo.png" });
    const { hash } = new URL(deletion.getAttribute("href") ?? "");

    go(`/delete${hash}`);
    await user.click(await screen.findByRole("button", { name: "Delete the file" }));
    expect(await screen.findByRole("heading", { name: "The file is deleted" })).toBeVisible();
  });

  it("solves the captcha of the site, then uploads the file", async () => {
    const captcha = { provider: "hcaptcha", site_key: "site key", uploads: 10 } as const;
    window.hcaptcha = {
      render: (container, { sitekey, callback }) => {
        const button = document.createElement("button");
        button.textContent = sitekey;
        button.addEventListener("click", () => callback("the token"));
        container.append(button);
        return "widget";
      },
      remove: () => undefined,
    };
    const { user, mock } = openSite("/", { config: mockConfig({ captcha }) });
    await user.upload(await screen.findByLabelText("Files to upload"), file);
    const step = await screen.findByRole("region", { name: "Captcha" });
    await user.click(await within(step).findByRole("button", { name: "site key" }));
    expect(await screen.findByRole("link", { name: "Delete file photo.png" })).toBeVisible();
    await waitFor(() => expect(step).not.toBeInTheDocument());
    expect(mock.requests).toContainEqual(
      expect.objectContaining({ path: "/v1/auth/captcha", body: { captcha: "the token" } }),
    );
    delete window.hcaptcha;
  });
});
