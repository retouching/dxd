import { screen, within } from "@testing-library/preact";
import { afterEach, expect, it, vi } from "vitest";
import { mockConfig } from "../mock/config";
import { dialog, ISSEI, openPanel } from "./support/panel";
import { openSite } from "./support/site";

afterEach(() => vi.unstubAllGlobals());

const COMMAND =
  'curl "https://api.example.com/v1/uploads?duration=604800" -H "Authorization: Bearer YOUR_API_KEY" -F "file=@photo.png"';

it("is open to everyone from the home page, and leads to the key after a login", async () => {
  const { user, path } = openSite("/", { accounts: [ISSEI] });
  const links = within(await screen.findByRole("navigation", { name: "Site" }));
  await user.click(links.getByRole("link", { name: "API" }));
  expect(await screen.findByRole("heading", { name: "Upload API" })).toBeVisible();
  expect(path()).toBe("/upload-api");
  expect(screen.getByText(COMMAND)).toBeVisible();

  await user.click(screen.getByRole("link", { name: "Log in to get your API key" }));
  await user.type(await screen.findByLabelText("Username"), ISSEI.username);
  await user.type(screen.getByLabelText("Password"), `${ISSEI.password}{Enter}`);
  await screen.findByRole("dialog", { name: "API key" });
  expect(path()).toBe("/account/api-key");
});

it("leads to the config of ShareX after a login", async () => {
  const { user, path } = openSite("/upload-api", { accounts: [ISSEI] });
  await user.click(await screen.findByRole("link", { name: "its config" }));
  await user.type(await screen.findByLabelText("Username"), ISSEI.username);
  await user.type(screen.getByLabelText("Password"), `${ISSEI.password}{Enter}`);
  await screen.findByRole("dialog", { name: "ShareX" });
  expect(path()).toBe("/account/sharex");
});

it("copies the example of each language", async () => {
  const { user } = openSite("/upload-api");
  const languages = within(await screen.findByRole("group", { name: "Language" }));
  expect(languages.getByRole("button", { pressed: true })).toHaveAccessibleName("curl");
  await user.click(screen.getByRole("button", { name: "Copy the example" }));
  expect(await screen.findByRole("button", { name: "Copied" })).toBeVisible();
  expect(await navigator.clipboard.readText()).toBe(COMMAND);

  for (const [language, address] of [
    ["JavaScript", 'const address = "https://api.example.com/v1/uploads?duration=604800";'],
    ["Python", '"https://api.example.com/v1/uploads",\n        params={"duration": 604800}'],
  ] as const) {
    await user.click(languages.getByRole("button", { name: language }));
    expect(languages.getByRole("button", { pressed: true })).toHaveAccessibleName(language);
    expect(screen.queryByText(COMMAND)).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Copy the example" }));
    const copied = await navigator.clipboard.readText();
    expect(copied).toContain(address);
    expect(copied).toContain("Bearer YOUR_API_KEY");
  }
});

it("comes from the window of the key, and leads back to it", async () => {
  const { user, path } = await openPanel("/account/api-key");
  await screen.findByRole("dialog", { name: "API key" });
  await user.click(dialog().getByRole("link", { name: "How to use it" }));
  await user.click(await screen.findByRole("link", { name: "Get your API key" }));
  await screen.findByRole("dialog", { name: "API key" });
  expect(path()).toBe("/account/api-key");
});

it.each([
  [true, "Without it, the file has no end date."],
  [false, "It is required on this site."],
])(
  "says what happens without a duration when permanent files are allowed: %s",
  async (permanent, text) => {
    const config = mockConfig();
    const user = { ...config.limits.user, permanent };
    openSite("/upload-api", { config: { ...config, limits: { ...config.limits, user } } });
    expect(await screen.findByText(new RegExp(text))).toBeVisible();
  },
);
