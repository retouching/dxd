import { screen, waitFor } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import { find } from "@/router/addresses";
import { readPlace } from "@/router/place";
import { createRouter, type Router } from "@/router/router";
import { ROUTES } from "@/router/routes";
import { connect, memoryBrowser, openSite } from "./support/site";

afterEach(() => vi.unstubAllGlobals());

describe("find", () => {
  it.each([
    ["/", "/", "", []],
    ["/album/p7w3", "/album/:id", "p7w3", []],
    ["/files", "/files", "", []],
    ["/files/rename/k2m9", "/files", "", ["rename", "k2m9"]],
    ["/files/delete", "/files", "", ["delete"]],
    ["/albums/new", "/albums", "", ["new"]],
    ["/albums/p7w3", "/albums/:id", "p7w3", []],
    ["/albums/p7w3/add", "/albums/:id", "p7w3", ["add"]],
    ["/albums/rename/p7w3", "/albums", "", ["rename", "p7w3"]],
    ["/account/passkeys", "/account/passkeys", "", []],
    ["/account/passkeys/new", "/account/passkeys", "", ["new"]],
    ["/account/two-factor", "/account", "", ["two-factor"]],
    ["/admin/accounts/new", "/admin/accounts", "", ["new"]],
    ["/admin/accounts/a1/ban", "/admin/accounts/:id", "a1", ["ban"]],
    ["/admin/accounts/a1/files", "/admin/accounts/:id/files", "a1", []],
    ["/admin/accounts/a1/files/delete/k2", "/admin/accounts/:id/files", "a1", ["delete", "k2"]],
    ["/admin/files/account", "/admin/files", "", ["account"]],
  ])("finds the page of %s", (address, path, id, rest) => {
    expect(find(address)).toEqual({ path, id, rest });
  });

  it.each([
    "/nope",
    "/album",
    "/files/rename",
    "/files/steal/k2m9",
    "/files/rename/k2m9/more",
    "/account/toString",
    "/admin/nope",
    "/admin/pages/faq/more",
  ])("finds no page for %s", (address) => {
    expect(find(address)).toBeUndefined();
  });
});

describe("readPlace", () => {
  it.each([
    ["/files?page=2#a", "", "/files", "?page=2", "a"],
    ["/host/files/", "/host", "/files", "", ""],
    ["/host", "/host", "/", "", ""],
    ["/hosting", "/host", "/hosting", "", ""],
    ["//example.com/files", "", "/files", "", ""],
  ])("reads %s in the folder “%s”", (address, base, path, search, hash) => {
    expect(readPlace(address, null, base)).toMatchObject({ path, search, hash });
  });

  it("keeps only what the router left in the history", () => {
    expect(readPlace("/", { above: true, next: "/files", other: 1 }, "").state).toEqual({
      above: true,
      next: "/files",
    });
    expect(readPlace("/", { above: "yes", next: 3 }, "").state).toEqual({ above: false });
    expect(readPlace("/", "text", "").state).toEqual({ above: false });
  });
});

describe("the history", () => {
  async function open(
    address: string,
    base = "",
  ): Promise<{ router: Router; browser: ReturnType<typeof memoryBrowser> }> {
    const browser = memoryBrowser(address);
    const router = createRouter({ api: connect().api, browser, base });
    await router.start();
    return { router, browser };
  }

  it("keeps the folder of the site in its addresses", async () => {
    const { router, browser } = await open("/host/login?mascot=rias", "/host");
    expect(router.now()).toMatchObject({ path: "/login", search: "?mascot=rias" });
    expect(router.hrefOf("/files", { page: 2, q: "a b" })).toBe("/host/files?page=2&q=a+b");
    expect(router.hrefOf("/files", true)).toBe("/host/files?mascot=rias");
    await router.go("/register");
    expect(browser.read().href).toBe("/host/register");
    expect(router.shown()?.route).toBe(ROUTES["/register"]);
  });

  it("does not add the same address twice", async () => {
    const { router } = await open("/");
    await router.go("/login");
    await router.go("/login");
    router.back();
    await waitFor(() => expect(router.shown()?.place.path).toBe("/"));
  });

  it("shows the last page that somebody asks for, even when another one loads later", async () => {
    const { router } = await open("/");
    await Promise.all([router.go("/login"), router.go("/register"), router.go("/reset")]);
    expect(router.shown()?.place.path).toBe("/reset");
  });

  it("asks before a page is left, with a link and with the Back button", async () => {
    const { router, browser } = await open("/");
    await router.go("/login");
    const asked: (() => void)[] = [];
    const free = router.guard((_, leave) => asked.push(leave) > 0);

    await router.go("/register");
    expect(router.now().path).toBe("/login");
    router.back();
    expect(router.now().path).toBe("/login");
    expect(router.shown()?.place.path).toBe("/login");
    expect(asked).toHaveLength(2);

    asked[1]?.();
    expect(router.now().path).toBe("/");
    await waitFor(() => expect(router.shown()?.place.path).toBe("/"));
    free();
    browser.move(1);
    await waitFor(() => expect(router.shown()?.place.path).toBe("/login"));
  });

  it("loads the site again when the code of a page is gone", async () => {
    const { router, browser } = await open("/", "/host");
    vi.spyOn(ROUTES["/login"], "load").mockRejectedValueOnce(new TypeError("no such file"));
    await router.go("/login");
    expect(browser.loaded).toEqual(["/host/login"]);
    expect(router.shown()?.place.path).toBe("/");
  });

  it("fails when the code of the first page does not load", async () => {
    vi.spyOn(ROUTES["/"], "load").mockRejectedValueOnce(new TypeError("no such file"));
    await expect(open("/")).rejects.toThrow("no such file");
  });
});

describe("a link", () => {
  it("loads the code of its page when somebody points at it", async () => {
    const { user } = openSite("/");
    const link = await screen.findByRole("link", { name: "Log in" });
    const load = vi.spyOn(ROUTES["/login"], "load");
    await user.hover(link);
    expect(load).toHaveBeenCalledTimes(1);
  });

  it("leaves the other tabs and windows to the browser", async () => {
    const { user, path } = openSite("/");
    const link = await screen.findByRole("link", { name: "Log in" });
    const stop = vi.fn((event: Event) => event.preventDefault()); // the test has no other tab
    window.addEventListener("click", stop);
    await user.keyboard("{Control>}");
    await user.click(link);
    await user.keyboard("{/Control}");
    window.removeEventListener("click", stop);
    expect(stop.mock.calls[0]?.[0].defaultPrevented).toBe(true);
    expect(path()).toBe("/");
  });

  it("starts the next page at its top, and leaves the way back to the browser", async () => {
    const scroll = vi.spyOn(window, "scrollTo");
    const { user, go } = openSite("/");
    await user.click(await screen.findByRole("link", { name: "Log in" }));
    await screen.findByLabelText("Username");
    expect(scroll).toHaveBeenLastCalledWith(0, 0);
    scroll.mockClear();
    go("/");
    await screen.findByRole("link", { name: "Log in" });
    expect(scroll).not.toHaveBeenCalled(); // the browser finds the place where it was
  });
});
