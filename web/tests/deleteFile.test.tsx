import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { DeleteFile } from "@/components/DeleteFile";
import { exampleConfig } from "@/fake/examples";
import { chooseMascot } from "@/mascots";
import { routeTree } from "@/routeTree.gen";
import { type DeleteByLink, InvalidLinkError } from "@/upload/deletion";

async function show(deleteByLink: DeleteByLink): Promise<UserEvent> {
  const root = createRootRoute({
    component: () => (
      <DeleteFile
        config={exampleConfig()}
        mascot={chooseMascot("rias")}
        code="q7v1c8zt3hn5"
        deleteByLink={deleteByLink}
      />
    ),
  });
  const history = createMemoryHistory();
  render(<RouterProvider router={createRouter({ routeTree: root, history })} />);
  await screen.findByRole("heading", { name: "Delete this file?" });
  return userEvent.setup();
}

const confirmation = (): HTMLElement => screen.getByRole("button", { name: "Delete the file" });

describe("a deletion link", () => {
  it("deletes nothing before the confirmation, then deletes once", async () => {
    const answer = Promise.withResolvers<void>();
    const deleteByLink = vi.fn<DeleteByLink>().mockReturnValue(answer.promise);
    const user = await show(deleteByLink);
    expect(deleteByLink).not.toHaveBeenCalled();

    await user.click(confirmation());
    await user.click(screen.getByRole("button", { name: "Deleting…" }));
    expect(deleteByLink).toHaveBeenCalledExactlyOnceWith("q7v1c8zt3hn5");

    answer.resolve();
    expect(await screen.findByRole("heading", { name: "The file is deleted" })).toHaveFocus();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("says when no file has this code", async () => {
    const user = await show(() => Promise.reject(new InvalidLinkError()));
    await user.click(confirmation());
    expect(
      await screen.findByRole("heading", { name: "This deletion link does not work" }),
    ).toHaveFocus();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });

  it("can try again after another error", async () => {
    const deleteByLink = vi
      .fn<DeleteByLink>()
      .mockRejectedValueOnce(new Error("The server does not answer."))
      .mockResolvedValue();
    const user = await show(deleteByLink);
    await user.click(confirmation());
    await waitFor(() =>
      expect(screen.getByRole("alert")).toHaveTextContent("The server does not answer."),
    );
    await user.click(confirmation());
    expect(await screen.findByRole("heading", { name: "The file is deleted" })).toBeVisible();
  });
});

describe("the address of a deletion link", () => {
  it.each([
    ["/delete#q7v1c8zt3hn5", "Delete this file?"],
    ["/delete", "This deletion link does not work"],
  ])("opens %s with the title %s", async (address, title) => {
    const history = createMemoryHistory({ initialEntries: [address] });
    render(<RouterProvider router={createRouter({ routeTree, history })} />);
    expect(await screen.findByRole("heading", { name: title })).toBeVisible();
  });

  it("leads home to keep the file", async () => {
    const history = createMemoryHistory({ initialEntries: ["/delete#q7v1c8zt3hn5"] });
    render(<RouterProvider router={createRouter({ routeTree, history })} />);
    await userEvent.click(await screen.findByRole("link", { name: "Keep it" }));
    expect(await screen.findByRole("button", { name: /^Choose files/ })).toBeVisible();
  });
});
