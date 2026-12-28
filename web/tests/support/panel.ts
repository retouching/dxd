import { screen, waitFor, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { expect } from "vitest";
import type { MockAccount } from "../../mock/accounts";
import type { MockApi, MockOptions } from "../../mock/api";
import type { MockFile } from "../../mock/library";
import { openSite } from "./site";

export const ISSEI: MockAccount = { username: "issei", password: "long enough" };

/** Files of the account, the first one first in its list. */
export function files(count: number, changes: Partial<MockFile> = {}): readonly MockFile[] {
  return Array.from({ length: count }, (_, index) => ({
    id: `file${index + 1}`,
    name: `photo ${index + 1}.png`,
    owner: "issei",
    category: "image",
    ...changes,
  }));
}

/** Opens an address that asks for a login, then logs in the first account, which opens the panel. */
export async function logIn(
  options: MockOptions = {},
  address = "/login",
): Promise<ReturnType<typeof openSite>> {
  const { accounts = [ISSEI], ...others } = options;
  const [account] = accounts;
  const site = openSite(address, { accounts, ...others });
  await site.user.type(await screen.findByLabelText("Username"), account?.username ?? "");
  await site.user.type(screen.getByLabelText("Password"), `${account?.password}{Enter}`);
  if (account?.code !== undefined) {
    await site.user.type(await screen.findByLabelText("Code"), `${account.code}{Enter}`);
  }
  await screen.findByRole("navigation", { name: "Panel" });
  return site;
}

/** Logs in, then opens a page of the panel. */
export async function openPanel(
  address: string,
  options: MockOptions = {},
  prepare?: (mock: MockApi) => void,
): Promise<ReturnType<typeof openSite>> {
  const site = await logIn(options);
  const start = await screen.findByRole("heading", { name: "Files" });
  prepare?.(site.mock);
  if (address !== "/files") {
    site.go(address);
    if (!address.startsWith("/files")) {
      await waitFor(() => expect(start).not.toBeInTheDocument());
    }
  }
  return site;
}

/** Chooses an action in the menu of a row. */
export async function choose(user: UserEvent, item: string, action: string): Promise<void> {
  await user.click(await screen.findByRole("button", { name: `More for ${item}` }));
  await user.click(screen.getByRole("menuitem", { name: action }));
}

export function dialog(): ReturnType<typeof within> {
  return within(screen.getByRole("dialog"));
}

/** Waits until no window is open. */
export async function closed(): Promise<void> {
  await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
}

/** The row of a setting, by its title. */
export function row(title: string): ReturnType<typeof within> {
  const found = screen.getAllByRole("listitem").find((item) => item.textContent?.startsWith(title));
  return within(found ?? document.body);
}

/** The names in a list, in their order. */
export function names(list: string): readonly (string | null)[] {
  return within(screen.getByRole("list", { name: list }))
    .getAllByRole("link")
    .map((link) => link.textContent);
}
