import { screen, waitFor, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { checkNewAccount } from "@/account/registration";
import { refuse } from "../mock/answer";
import type { MockApi, MockOptions } from "../mock/api";
import { mockConfig } from "../mock/config";
import { fakeCaptcha } from "./support/captcha";
import { openSite } from "./support/site";

const OPEN = mockConfig({ registration_mode: "open" });
const INVITE = mockConfig({ registration_mode: "invite" });
const PASSWORD = "long enough";

function open(
  address = "/register",
  options: MockOptions = {},
  prepare?: (mock: MockApi) => void,
): ReturnType<typeof openSite> {
  const accounts = [{ username: "issei", password: PASSWORD }];
  return openSite(address, { accounts, config: OPEN, ...options }, prepare);
}

async function enter(
  user: UserEvent,
  username: string,
  password = PASSWORD,
  again = password,
): Promise<void> {
  const values = { Username: username, Password: password, "Password again": again };
  await screen.findByLabelText("Username");
  for (const [label, value] of Object.entries(values)) {
    const field = screen.getByLabelText(label);
    await user.clear(field);
    await user.type(field, value);
  }
  await user.keyboard("{Enter}");
}

async function findFiles(): Promise<void> {
  expect(await screen.findByRole("heading", { name: "Files" })).toBeVisible();
}

function count(mock: MockApi, path: string): number {
  return mock.requests.filter((request) => request.path === path).length;
}

describe("the registration page", () => {
  it("creates an account and opens its session", async () => {
    const { user, mock, go } = open();
    await enter(user, "Kiba_Yuuto");
    await findFiles();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({
        path: "/v1/auth/register",
        body: { username: "Kiba_Yuuto", password: PASSWORD },
      }),
    );
    expect(count(mock, "/v1/auth/anonymous")).toBe(1);

    go("/login");
    expect(await screen.findByText("Kiba_Yuuto")).toBeVisible();
  });

  it("puts the invite of its address in its field", async () => {
    const { user, mock } = open("/register#the-code", {
      config: INVITE,
      invites: [{ code: "the-code" }],
    });
    expect(await screen.findByLabelText("Invite code")).toHaveValue("the-code");
    await enter(user, "kiba");
    await findFiles();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({
        path: "/v1/auth/register",
        body: { username: "kiba", password: PASSWORD, invite: "the-code" },
      }),
    );
  });

  it.each(["the-code", " the-code "])("takes the invite %j by hand", async (typed) => {
    const { user, mock } = open("/register", {
      config: INVITE,
      invites: [{ code: "the-code" }],
    });
    await user.type(await screen.findByLabelText("Invite code"), typed);
    await enter(user, "kiba");
    await findFiles();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({
        path: "/v1/auth/register",
        body: { username: "kiba", password: PASSWORD, invite: "the-code" },
      }),
    );
  });

  it("asks for the invite first, without a request", async () => {
    const { user, mock } = open("/register", { config: INVITE });
    await enter(user, "kiba");
    const invite = screen.getByLabelText("Invite code");
    expect(invite).toHaveFocus();
    expect(invite).toHaveAccessibleDescription(/Enter the code of your invite\.$/);
    expect(count(mock, "/v1/auth/register")).toBe(0);
  });

  it("keeps the form when the invite does not work", async () => {
    const { user } = open("/register#old", {
      config: INVITE,
      invites: [{ code: "the-code" }],
    });
    await enter(user, "kiba");
    const invite = screen.getByLabelText("Invite code");
    await waitFor(() => expect(invite).toHaveAccessibleDescription(/Ask an admin for another one/));
    expect(invite).toHaveFocus();
    expect(screen.getByLabelText("Username")).toHaveValue("kiba");
    await user.clear(invite);
    await user.type(invite, "the-code{Enter}");
    await findFiles();
  });

  it("asks for no invite when registration is open to everyone", async () => {
    const { user, mock } = open("/register#the-code");
    await enter(user, "kiba");
    await findFiles();
    expect(screen.queryByLabelText("Invite code")).not.toBeInTheDocument();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({ body: { username: "kiba", password: PASSWORD } }),
    );
  });

  it("says what is wrong in each field, without a request", async () => {
    const { user, mock } = open();
    await enter(user, "a b", "short", "other");
    const username = screen.getByLabelText("Username");
    expect(username).toHaveFocus();
    expect(username).toHaveAccessibleDescription(
      "3 to 32 letters, digits, - or _ Use 3 to 32 letters without accents, digits, - or _.",
    );
    expect(screen.getByLabelText("Password")).toHaveAccessibleDescription(
      "At least 8 characters Use at least 8 characters.",
    );
    expect(screen.getByLabelText("Password again")).toHaveAccessibleDescription(
      "The two passwords are different.",
    );
    expect(count(mock, "/v1/auth/register")).toBe(0);

    await enter(user, "kiba");
    await findFiles();
  });

  it("asks for another username when somebody has it", async () => {
    const { user } = open();
    await enter(user, "Issei");
    const username = screen.getByLabelText("Username");
    await waitFor(() => expect(username).toHaveAccessibleDescription(/already has this username/));
    expect(username).toHaveFocus();
    expect(screen.getByLabelText("Password")).toHaveValue(PASSWORD);
  });

  it("keeps the form when the server does not answer", async () => {
    const { user } = open("/register", {}, (mock) => mock.failNext(/register/));
    await enter(user, "kiba");
    expect(await screen.findByText(/^The server does not answer/)).toHaveRole("alert");
    await user.click(screen.getByRole("button", { name: "Create the account" }));
    await findFiles();
  });

  it("creates one account when the button is pressed twice", async () => {
    const { user, mock } = open();
    await enter(user, "kiba", PASSWORD, "other");
    const again = screen.getByLabelText("Password again");
    await user.clear(again);
    await user.type(again, PASSWORD);
    await user.dblClick(screen.getByRole("button", { name: "Create the account" }));
    await findFiles();
    expect(count(mock, "/v1/auth/register")).toBe(1);
  });

  it.each([
    ["open", "/register"],
    ["invite", "/register#the-code"],
  ] as const)(
    "solves one captcha for the account and its login in the mode %s",
    async (registration_mode, address) => {
      fakeCaptcha();
      const captcha = { provider: "turnstile", site_key: "site key", uploads: 10 } as const;
      const { user, mock } = open(address, {
        config: mockConfig({ registration_mode, captcha }),
        invites: [{ code: "the-code" }],
      });
      await enter(user, "kiba");
      const step = await screen.findByRole("region", { name: "Captcha" });
      expect(step).toHaveTextContent("Solve the captcha to create your account.");
      await user.click(await within(step).findByRole("button", { name: "I am human" }));
      await findFiles();
      expect(count(mock, "/v1/auth/captcha")).toBe(1);
    },
  );

  it("sends what the fields hold when the captcha is solved", async () => {
    fakeCaptcha();
    const captcha = { provider: "turnstile", site_key: "site key", uploads: 10 } as const;
    const { user, mock } = open("/register", { config: { ...OPEN, captcha } });
    await enter(user, "kiba");
    const button = await screen.findByRole("button", { name: "I am human" });
    await user.type(screen.getByLabelText("Username"), "_yuuto");
    await user.click(button);
    await findFiles();
    expect(mock.requests).toContainEqual(
      expect.objectContaining({ body: { username: "kiba_yuuto", password: PASSWORD } }),
    );
  });

  it("leads to the login page when the account exists but the login fails", async () => {
    const { user } = open("/register", {}, (mock) => mock.failNext(/login/));
    await enter(user, "kiba");
    expect(await screen.findByRole("heading", { name: "Your account is created" })).toHaveFocus();
    await user.click(screen.getByRole("link", { name: "Log in" }));
    expect(await screen.findByRole("heading", { name: "Log in" })).toBeVisible();
  });
});

describe("a registration that cannot work", () => {
  it("shows no form when registration is disabled", async () => {
    open("/register#the-code", { config: mockConfig({ registration_mode: "disabled" }) });
    expect(await screen.findByRole("heading", { name: "Registration is closed" })).toBeVisible();
    expect(screen.queryByLabelText("Username")).not.toBeInTheDocument();
  });

  it("says that the registration closed after the page opened", async () => {
    const { user } = open("/register", {}, (mock) =>
      mock.failNext(/register/, refuse(403, "registration_closed", "Registration is closed")),
    );
    await enter(user, "kiba");
    expect(await screen.findByRole("heading", { name: "Registration is closed" })).toHaveFocus();
  });
});

describe("somebody who is logged in", () => {
  it("can log out, then use an invite", async () => {
    const { user, go } = open("/login", { config: INVITE, invites: [{ code: "the-code" }] });
    await user.type(await screen.findByLabelText("Username"), "issei");
    await user.type(screen.getByLabelText("Password"), `${PASSWORD}{Enter}`);
    await findFiles();
    go("/register#the-code");
    await screen.findByRole("heading", { name: "You are logged in" });
    await user.click(await screen.findByRole("button", { name: "Log out" }));
    await enter(user, "kiba");
    await findFiles();
  });
});

describe("the rules of a new account", () => {
  it.each(["abc", "a".repeat(32), "Kiba-Yuuto_7"])("accepts the username %s", (username) => {
    expect(checkNewAccount({ username, password: PASSWORD, again: PASSWORD })).toEqual({});
  });

  it.each(["", "ab", "a".repeat(33), "a b", "élise", "a.b", "abc\n"])(
    "refuses the username %j",
    (username) => {
      const refusals = checkNewAccount({ username, password: PASSWORD, again: PASSWORD });
      expect(Object.keys(refusals)).toEqual(["username"]);
    },
  );

  it("counts characters as the server does", () => {
    const [seven, eight] = ["😺".repeat(7), "😺".repeat(8)];
    const check = (password: string): string[] =>
      Object.keys(checkNewAccount({ username: "kiba", password, again: password }));
    expect(check(seven)).toEqual(["password"]);
    expect(check(eight)).toEqual([]);
  });
});
