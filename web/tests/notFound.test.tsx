import { act, fireEvent, screen, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LINES } from "@/components/lost/lines";
import { openSite } from "./support/site";

async function open(address: string): Promise<UserEvent> {
  const { user } = openSite(address);
  await screen.findByRole("heading", { name: "404: there is no page at this address" });
  return user;
}

/** What a screen reader says. The letters appear one by one next to it. */
function spoken(): string {
  return screen.getByRole("main").querySelector("[aria-live]")?.textContent ?? "";
}

afterEach(() => vi.useRealTimers());

describe("an address without a page", () => {
  it.each(["novel", "puzzle", "trail"])("leads home from the scene %s", async (scene) => {
    const user = await open(`/nothing/here?scene=${scene}`);
    await user.click(screen.getByRole("link", { name: "Go to the home page" }));
    expect(await screen.findByRole("button", { name: /^Choose files/ })).toBeVisible();
  });

  it("shows another scene and another mascot when its window closes", async () => {
    const user = await open("/nothing?scene=novel&mascot=rias");
    const close = (): HTMLElement => screen.getByRole("button", { name: /^Close this window/ });
    await user.click(close());
    expect(screen.getByRole("button", { name: "Another picture" })).toBeVisible();
    expect(close()).toHaveFocus();
    await user.click(close());
    expect(screen.getByRole("img", { name: "Asia Argento" })).toBeVisible();
    expect(screen.getByRole("button", { name: "Clean the screen" })).toBeVisible();
    await user.click(close());
    expect(screen.getByText("Koneko Toujou")).toBeVisible();
  });
});

describe("the mascot of the page that does not exist", () => {
  it("is the one of the next page", async () => {
    const user = await open("/nothing?scene=novel&mascot=rias");
    await user.click(screen.getByRole("button", { name: "Call someone else" }));
    await user.click(screen.getByRole("link", { name: "Go to the home page" }));
    await screen.findByRole("button", { name: /^Choose files/ }); // the page draws its circle again once it is ready
    expect(screen.getByRole("img", { name: "Akeno Himejima in a magic circle" })).toBeVisible();
  });
});

describe("the visual novel", () => {
  it("writes a line letter by letter, and all of it after a click", async () => {
    await open("/nothing?scene=novel&mascot=koneko");
    vi.useFakeTimers();
    const next = screen.getByRole("button", { name: "Hear something else" });
    fireEvent.click(next); // the end of the first line
    fireEvent.click(next);
    const line = spoken();
    const written = (): string => {
      const text = screen.getAllByText((_, element) => element?.textContent === line).at(-1);
      return text?.firstChild?.textContent ?? "";
    };
    expect(LINES.koneko).toContain(line);
    act(() => {
      vi.advanceTimersByTime(28 * 4);
    });
    expect(written()).toBe(line.slice(0, 4));
    fireEvent.click(next);
    expect(written()).toBe(line);
    fireEvent.click(next);
    expect(spoken()).not.toBe(line);
  });

  it("lets another mascot speak", async () => {
    const user = await open("/nothing?scene=novel&mascot=irina");
    expect(LINES.irina).toContain(spoken());
    await user.click(screen.getByRole("button", { name: "Call someone else" }));
    expect(screen.getByRole("img", { name: "Rias Gremory" })).toBeVisible();
    expect(LINES.rias).toContain(spoken());
  });
});

describe("the puzzle", () => {
  it("moves the pieces next to the gap, with a click or an arrow key", async () => {
    vi.spyOn(Math, "random").mockReturnValue(0);
    const user = await open("/nothing?scene=puzzle&mascot=asia");
    const names = (): string[] =>
      screen
        .getAllByRole("button", { name: /^Piece/ })
        .map((piece) => piece.getAttribute("aria-label") ?? "");
    const before = names();
    expect(before).toHaveLength(8);
    for (const piece of screen.getAllByRole("button", { name: /^Piece/ })) {
      await user.click(piece);
    }
    expect(names()).not.toEqual(before);

    const middle = names();
    await user.keyboard("{ArrowUp}{ArrowDown}{ArrowLeft}{ArrowRight}");
    await user.keyboard("{ArrowUp}{ArrowLeft}");
    expect(names()).not.toEqual(middle);
  });
});

describe("the window that leaves a trail", () => {
  it("leaves room for its first copies below the name of the site", async () => {
    await open("/nothing?scene=trail&mascot=xenovia");
    const scene = screen
      .getByRole("button", { name: "Clean the screen" })
      .closest<HTMLElement>("[style*=margin-top]");
    expect(scene?.style.marginTop).toBe("126px");
  });

  it("leaves copies where it goes, until the screen is clean", async () => {
    const user = await open("/nothing?scene=trail&mascot=xenovia");
    const copies = (): number =>
      screen.getAllByText("404: there is no page at this address").length - 1;
    await user.click(screen.getByRole("button", { name: "Clean the screen" }));
    expect(copies()).toBe(0);

    screen.getByRole("button", { name: /^Move this window/ }).focus();
    await user.keyboard("{ArrowRight}{ArrowRight}{ArrowDown}");
    expect(copies()).toBe(3);

    const handle = screen.getByRole("button", { name: /^Move this window/ });
    handle.setPointerCapture = vi.fn();
    fireEvent.pointerDown(handle, { clientX: 100, clientY: 100, pointerId: 1 });
    fireEvent.pointerMove(handle, { clientX: 160, clientY: 100, pointerId: 1 });
    fireEvent.pointerUp(handle, { pointerId: 1 });
    fireEvent.pointerMove(handle, { clientX: 300, clientY: 300, pointerId: 1 });
    expect(copies()).toBe(4);
    expect(within(screen.getByRole("main")).getAllByRole("heading")).toHaveLength(1);
  });
});
