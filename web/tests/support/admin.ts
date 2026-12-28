import { screen, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import type { MockAccount } from "../../mock/accounts";
import type { MockOptions } from "../../mock/api";
import { ISSEI, openPanel } from "./panel";

export const RIAS: MockAccount = {
  username: "rias",
  password: "long enough",
  role: "admin",
  code: "123456",
};

/** Logs in an admin, then opens a page of the panel. */
export function openAdmin(
  address: string,
  options: MockOptions = {},
): ReturnType<typeof openPanel> {
  return openPanel(address, { accounts: [RIAS, ISSEI], ...options });
}

/** Answers the question of the site about who is there, as an admin does. */
export async function confirmAdmin(user: UserEvent): Promise<void> {
  const question = within(await screen.findByRole("dialog", { name: "Confirm that it is you" }));
  await user.type(question.getByLabelText("Code"), "123456{Enter}");
}
