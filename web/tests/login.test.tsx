import { screen, waitFor, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { MockAccount } from "../mock/accounts";
import { refuse } from "../mock/answer";
import type { MockApi, MockOptions } from "../mock/api";
import { mockConfig } from "../mock/config";
import { fakeCaptcha } from "./support/captcha";
import { openSite } from "./support/site";

const ISSEI: MockAccount = { username: "issei", password: "long enough" };
const RIAS: MockAccount = { username: "rias", password: "long enough", code: "123456" };

const file = new File(["content"], "photo.png");

function open(
  options: MockOptions = {},
  prepare?: (mock: MockApi) => void,
): ReturnType<typeof openSite> {
  return openSite("/login", { accounts: [ISSEI, RIAS], ...options }, prepare);
}

async function enter(user: UserEvent, username: string, password: string): Promise<void> {
  const name = await screen.findByLabelText("Username");
  await user.clear(name);
  await user.type(name, username);
  await user.type(screen.getByLabelText("Password"), `${password}{Enter}`);
}

async function findFiles(): Promise<HTMLElement> {
  return await screen.findByRole("heading", { name: "Files" });
}

function paths(mock: MockApi): string[] {
  return mock.requests.map(({ path }) => path);
}

afterEach(() => vi.unstubAllGlobals());

describe("the login page", () => {
  it("logs in, then uploads with the account", async () => {
    const { user, mock } = open();
    await enter(user, "issei", "long enough");
    await findFiles();
    await user.click(screen.getByRole("link", { name: "Upload files" }));
    expect(await screen.findByRole("link", { name: "Your files" })).toBeVisible();
    expect(screen.getByText("5 GB")).toBeVisible();

    await user.upload(screen.getByLabelText("Files to upload"), file);
    expect(await screen.findByRole("button", { name: "Copy link of photo.png" })).toBeVisible();
    expect(screen.queryByRole("link", { name: "Delete file photo.png" })).not.toBeInTheDocument();
    expect(paths(mock).filter((path) => path === "/v1/auth/anonymous")).toHaveLength(1);
  });

  it("lets an account keep a file without an end date", async () => {
    const { user } = open();
    await enter(user, "issei", "long enough");
    await findFiles();
    await user.click(screen.getByRole("link", { name: "Upload files" }));
    await user.click(await screen.findByRole("button", { name: /^Options/ }));
    await user.selectOptions(screen.getByLabelText("Keep for"), "Permanent");
    expect(screen.getByRole("button", { name: /^Options/ })).toHaveTextContent(
      "Public, permanent, no password",
    );
    await user.upload(screen.getByLabelText("Files to upload"), file);
    expect(await screen.findByText(/permanent$/)).toBeVisible();
  });

  it("asks for the password again after a wrong one, and keeps the username", async () => {
    const { user } = open();
    await enter(user, "issei", "wrong password");
    const password = await screen.findByLabelText("Password");
    await waitFor(() => expect(password).toBeInvalid());
    expect(password).toHaveAccessibleDescription("Wrong username or password.");
    expect(password).toHaveFocus();
    expect(screen.getByLabelText("Username")).toHaveValue("issei");

    await user.keyboard("long enough{Enter}"); // it replaces the wrong one
    await findFiles();
  });

  it("keeps the password when the server does not answer", async () => {
    const { user } = open({}, (mock) => mock.failNext(/login/));
    await enter(user, "issei", "long enough");
    const password = screen.getByLabelText("Password");
    await waitFor(() =>
      expect(password).toHaveAccessibleDescription(/^The server does not answer/),
    );
    await user.keyboard("{Enter}");
    await findFiles();
  });

  it("sends nothing without a username and a password", async () => {
    const { user, mock } = open();
    await user.click(await screen.findByRole("button", { name: "Log in" }));
    expect(paths(mock)).not.toContain("/v1/auth/login");
  });

  it("logs in once when the button is pressed twice", async () => {
    const { user, mock } = open();
    await user.type(await screen.findByLabelText("Username"), "issei");
    await user.type(screen.getByLabelText("Password"), "long enough");
    await user.dblClick(screen.getByRole("button", { name: "Log in" }));
    await findFiles();
    expect(paths(mock).filter((path) => path === "/v1/auth/login")).toHaveLength(1);
  });

  it("asks for a code after the password of an account with two-factor authentication", async () => {
    const { user, mock } = open();
    await enter(user, "rias", "long enough");
    const code = await screen.findByLabelText("Code");
    expect(code).toHaveFocus();
    expect(code).toHaveAccessibleDescription("The 6 digits that your app shows");

    await user.type(code, "000000{Enter}");
    await waitFor(() => expect(code).toBeInvalid());
    expect(code).toHaveAccessibleDescription(
      "The 6 digits that your app shows This code is wrong or was already used.",
    );
    await user.keyboard("123456{Enter}");
    await findFiles();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({
        path: "/v1/auth/login/two-factor",
        body: { challenge_token: "rias", code: "123456" },
      }),
    );
  });

  it("takes a recovery code", async () => {
    const { user } = open({ accounts: [{ ...RIAS, code: "K3J9QX2M7P" }] });
    await enter(user, "rias", "long enough");
    const field = await screen.findByLabelText("Code");
    await user.type(field, "000000{Enter}");
    await waitFor(() => expect(field).toBeInvalid());
    await user.click(screen.getByRole("button", { name: "Use a recovery code" }));
    expect(screen.getByLabelText("Recovery code")).toHaveAccessibleDescription(
      "One of the 10 codes that you saved",
    );
    await user.keyboard("K3J9QX2M7P{Enter}");
    await findFiles();
  });

  it("goes back to the password when the code comes too late", async () => {
    const { user } = open({}, (mock) =>
      mock.failNext(/two-factor/, refuse(401, "challenge_invalid", "This step expired")),
    );
    await enter(user, "rias", "long enough");
    await user.type(await screen.findByLabelText("Code"), "123456{Enter}");
    const password = await screen.findByLabelText("Password");
    expect(password).toHaveFocus();
    expect(password).toHaveAccessibleDescription(
      "The login took too long. Enter your password again.",
    );
  });

  it("solves the captcha of the site, then logs in", async () => {
    fakeCaptcha();
    const captcha = { provider: "turnstile", site_key: "site key", uploads: 10 } as const;
    const { user } = open({ config: mockConfig({ captcha }) });
    await enter(user, "issei", "wrong password");
    const step = await screen.findByRole("region", { name: "Captcha" });
    expect(step).toHaveTextContent("Solve the captcha to log in.");
    await user.click(await within(step).findByRole("button", { name: "I am human" }));

    // The same captcha is enough for the next try.
    await waitFor(() => expect(screen.getByLabelText("Password")).toBeInvalid());
    expect(step).not.toBeInTheDocument();
    await user.keyboard("long enough{Enter}");
    await findFiles();
  });

  it.each(["open", "invite"] as const)(
    "links to the registration in the mode %s",
    async (registration_mode) => {
      open({ config: mockConfig({ registration_mode }) });
      expect(await screen.findByRole("link", { name: "Create an account" })).toHaveAttribute(
        "href",
        "/register",
      );
    },
  );

  it("does not link to the registration when it is disabled", async () => {
    open({ config: mockConfig({ registration_mode: "disabled" }) });
    await screen.findByLabelText("Username");
    expect(screen.queryByRole("link", { name: "Create an account" })).not.toBeInTheDocument();
  });
});

describe("a passkey", () => {
  class Passkey {
    static parseRequestOptionsFromJSON(options: unknown): unknown {
      return options;
    }
    toJSON(): unknown {
      return { id: "passkey of issei" };
    }
  }

  function stubPasskeys(get: () => Promise<unknown>): void {
    vi.stubGlobal("PublicKeyCredential", Passkey);
    vi.stubGlobal("navigator", { ...navigator, credentials: { get } });
  }

  it("logs in without a password", async () => {
    const get = vi.fn<() => Promise<unknown>>().mockResolvedValue(new Passkey());
    stubPasskeys(get);
    const { user, mock } = open();
    await user.click(await screen.findByRole("button", { name: "Use a passkey" }));
    await findFiles();
    expect(get).toHaveBeenCalledExactlyOnceWith({
      publicKey: expect.objectContaining({ challenge: "AAAA", userVerification: "required" }),
    });
    expect(mock.requests).toContainEqual(
      expect.objectContaining({
        path: "/v1/auth/passkey",
        body: { challenge_token: "passkey", credential: { id: "passkey of issei" } },
      }),
    );
  });

  it("leaves the choice after a cancellation", async () => {
    stubPasskeys(() => Promise.reject(new DOMException("cancelled", "NotAllowedError")));
    const { user } = open();
    await user.type(await screen.findByLabelText("Password"), "long enough");
    await user.click(screen.getByRole("button", { name: "Use a passkey" }));
    expect(
      await screen.findByText("No passkey was used. Try again, or enter your password."),
    ).toBeVisible();
    expect(screen.getByLabelText("Password")).toHaveValue("long enough");
  });

  it("is not offered by a browser without passkeys", async () => {
    open();
    await screen.findByRole("button", { name: "Log in" });
    expect(screen.queryByRole("button", { name: "Use a passkey" })).not.toBeInTheDocument();
  });
});

describe("somebody who is logged in", () => {
  it("can log out from the login page", async () => {
    const { user, mock, go } = open();
    await enter(user, "issei", "long enough");
    await findFiles();
    go("/login");
    expect(await screen.findByRole("heading", { name: "You are logged in" })).toBeVisible();
    expect(screen.getByText("issei")).toBeVisible();
    await user.click(screen.getByRole("button", { name: "Log out" }));
    expect(await screen.findByRole("link", { name: "Log in" })).toBeVisible();
    expect(screen.getByText("250 MB")).toBeVisible();
    expect(paths(mock)).toContain("/v1/auth/logout");
  });

  it("can upload to a site that is closed to other people", async () => {
    const { user } = open({ config: mockConfig({ anonymous_uploads: false }) });
    await enter(user, "issei", "long enough");
    await user.click(await screen.findByRole("link", { name: "Upload files" }));
    await user.upload(await screen.findByLabelText("Files to upload"), file);
    expect(await screen.findByRole("button", { name: "Copy link of photo.png" })).toBeVisible();
  });
});
