import { screen, within } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import { checkText, readText } from "@/pages/text";
import { mockConfig } from "../mock/config";
import { openSite } from "./support/site";

afterEach(() => vi.unstubAllGlobals());

/** The blocks of a text, each with its lines. A link is between brackets. */
function read(text: string): readonly string[] {
  return readText(text).map(({ kind, lines }) => {
    const words = lines.map(({ pieces }) =>
      pieces.map((piece) => (piece.href ? `[${piece.text}](${piece.href})` : piece.text)).join(""),
    );
    return `${kind}: ${words.join(" | ")}`;
  });
}

describe("the text of a page", () => {
  it("has titles, paragraphs and lists", () => {
    const text =
      "# Hello\nOne line\nand another\n\nA paragraph\n- first\n* second\n\n- third\n## End";
    expect(read(text)).toEqual([
      "title: Hello",
      "paragraph: One line | and another",
      "paragraph: A paragraph",
      "list: first | second",
      "list: third",
      "title: End",
    ]);
  });

  it("makes links of the addresses, without the sign that ends the sentence", () => {
    expect(read("See https://example.com/a?b=1. Or write to help@example.com!")).toEqual([
      "paragraph: See [https://example.com/a?b=1](https://example.com/a?b=1). Or write to [help@example.com](mailto:help@example.com)!",
    ]);
  });

  it("never makes a link of anything else", () => {
    expect(read("javascript:alert(1) <b>data:text/html,x</b> #tag -5")).toEqual([
      "paragraph: javascript:alert(1) <b>data:text/html,x</b> #tag -5",
    ]);
  });

  it("is checked before it is saved", () => {
    expect(checkText({ content: " \n", enabled: true })).toHaveProperty("content");
    expect(checkText({ content: "", enabled: false })).toEqual({});
    expect(checkText({ content: "é".repeat(50_000), enabled: true })).toEqual({});
    expect(checkText({ content: "é".repeat(50_001), enabled: false })).toHaveProperty("content");
  });
});

describe("the pages that admins write", () => {
  it("are linked from the home page", async () => {
    const { user, path } = openSite("/", {
      config: mockConfig({ pages: ["faq", "terms"] }),
      pages: { faq: "# Who are you?\n<b>Nobody</b>, see https://example.com" },
    });
    const links = within(await screen.findByRole("navigation", { name: "Site" }));
    expect(links.queryByRole("link", { name: "Privacy" })).not.toBeInTheDocument();
    expect(links.getByRole("link", { name: "Terms" })).toBeVisible();
    await user.click(links.getByRole("link", { name: "FAQ" }));
    expect(path()).toBe("/faq");
    expect(await screen.findByRole("heading", { name: "Who are you?" })).toBeVisible();
    expect(screen.getByText("<b>Nobody</b>, see")).toBeVisible();
    expect(screen.getByRole("link", { name: "https://example.com" })).toBeVisible();
    const below = within(screen.getByRole("navigation", { name: "Site" }));
    await user.click(below.getByRole("link", { name: "Home" }));
    expect(path()).toBe("/");
  });

  it("do not exist while they are hidden", async () => {
    openSite("/privacy?scene=novel", { config: mockConfig({ pages: ["faq"] }) });
    expect(await screen.findByRole("heading", { name: /404/ })).toBeVisible();
  });

  it("say when they cannot be read", async () => {
    const { user } = openSite("/terms", { pages: { terms: "Be kind." } }, (mock) =>
      mock.failNext(/pages\/terms/),
    );
    expect(await screen.findByRole("alert")).toHaveTextContent("The server does not answer.");
    await user.click(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("Be kind.")).toBeVisible();
  });
});
