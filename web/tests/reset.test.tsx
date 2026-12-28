import { screen, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { ResetLinkError } from "@/account/password";
import type { MockApi, MockOptions } from "../mock/api";
import { mockConfig } from "../mock/config";
import { fakeCaptcha } from "./support/captcha";
import { connect, openSite } from "./support/site";

const OLD = "old password";
const NEW = "new password";
const OPTIONS = {
  accounts: [
    { username: "issei", password: OLD },
    { username: "rias", password: OLD },
  ],
  resets: { "the-code": "issei" },
};
const RESET = "/v1/auth/password-reset";

function open(
  address = "/reset#the-code",
  options: MockOptions = {},
  prepare?: (mock: MockApi) => void,
): ReturnType<typeof openSite> {
  return openSite(address, { ...OPTIONS, ...options }, prepare);
}

async function enter(user: UserEvent, password = NEW, again = password): Promise<void> {
  await screen.findByLabelText("Password again");
  for (const [label, value] of [
    ["Password", password],
    ["Password again", again],
  ] as const) {
    const field = screen.getByLabelText(label);
    await user.clear(field);
    await user.type(field, value);
  }
  await user.keyboard("{Enter}");
}

async function logIn(user: UserEvent, password: string): Promise<void> {
  await user.type(await screen.findByLabelText("Username"), "issei");
  await user.type(screen.getByLabelText("Password"), `${password}{Enter}`);
}

function resets(mock: MockApi): unknown[] {
  return mock.requests.filter(({ path }) => path === RESET).map(({ body }) => body);
}

describe("the page of a reset link", () => {
  it("changes the password, then leads to the login page", async () => {
    const { user, mock } = open();
    await enter(user);
    expect(await screen.findByRole("heading", { name: "Your password is changed" })).toHaveFocus();
    expect(resets(mock)).toEqual([{ code: "the-code", password: NEW }]);

    await user.click(screen.getByRole("link", { name: "Log in" }));
    await logIn(user, NEW);
    expect(await screen.findByRole("heading", { name: "Files" })).toBeVisible();
  });

  it("says what is wrong in each field, without a request", async () => {
    const { user, mock } = open();
    await enter(user, "short", "other");
    const password = screen.getByLabelText("Password");
    expect(password).toHaveFocus();
    expect(password).toHaveAccessibleDescription(
      "At least 8 characters Use at least 8 characters.",
    );
    expect(screen.getByLabelText("Password again")).toHaveAccessibleDescription(
      "The two passwords are different.",
    );
    expect(resets(mock)).toEqual([]);
  });

  it("keeps the form when the server does not answer", async () => {
    const { user } = open(undefined, {}, (mock) => mock.failNext(/password-reset/));
    await enter(user);
    expect(await screen.findByText(/^The server does not answer/)).toHaveRole("alert");
    expect(screen.getByLabelText("Password")).toHaveValue(NEW);
    await user.click(screen.getByRole("button", { name: "Change the password" }));
    expect(await screen.findByRole("heading", { name: "Your password is changed" })).toBeVisible();
  });

  it("solves the captcha of the site, then changes the password", async () => {
    fakeCaptcha();
    const captcha = { provider: "turnstile", site_key: "site key", uploads: 10 } as const;
    const { user } = open(undefined, { config: mockConfig({ captcha }) });
    await enter(user);
    const step = await screen.findByRole("region", { name: "Captcha" });
    expect(step).toHaveTextContent("Solve the captcha to change your password.");
    await user.click(await within(step).findByRole("button", { name: "I am human" }));
    expect(await screen.findByRole("heading", { name: "Your password is changed" })).toBeVisible();
  });

  it("logs out the account when this browser uses it", async () => {
    const { user, go } = open("/login");
    await logIn(user, OLD);
    await screen.findByRole("heading", { name: "Files" });
    go("/reset#the-code");
    await enter(user);
    await user.click(await screen.findByRole("link", { name: "Log in" }));
    expect(await screen.findByLabelText("Username")).toBeVisible();
  });
});

describe("a reset link that does not work", () => {
  it("shows no form without a code", async () => {
    open("/reset");
    expect(
      await screen.findByRole("heading", { name: "This reset link does not work" }),
    ).toBeVisible();
    expect(screen.queryByLabelText("Password")).not.toBeInTheDocument();
  });

  it("says so once the server has refused the code", async () => {
    const { user } = open("/reset#old");
    await enter(user);
    expect(
      await screen.findByRole("heading", { name: "This reset link does not work" }),
    ).toHaveFocus();
  });

  it("gives another chance to the next link", async () => {
    const { user, go } = open("/reset#old");
    await enter(user);
    await screen.findByRole("heading", { name: "This reset link does not work" });
    go("/reset#the-code");
    await enter(user);
    expect(await screen.findByRole("heading", { name: "Your password is changed" })).toBeVisible();
  });
});

describe("resetPassword", () => {
  it("works once, and closes the sessions of this account only", async () => {
    const { api } = connect(OPTIONS);
    await api.logIn.withPassword("rias", OLD);
    await api.resetPassword("the-code", NEW);
    expect(await api.account()).toMatchObject({ username: "rias" });
    await expect(api.resetPassword("the-code", NEW)).rejects.toThrow(ResetLinkError);

    await expect(api.logIn.withPassword("issei", OLD)).rejects.toThrow("Wrong username");
    await api.logIn.withPassword("issei", NEW);
    expect(await api.account()).toMatchObject({ username: "issei" });
  });
});
