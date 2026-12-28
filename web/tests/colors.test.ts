import { globSync, readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { MASCOTS } from "@/mascots";

const styles = readFileSync("src/styles.css", "utf8");

/** The colors of a block of styles.css, by name. */
function colors(start: string): Record<string, string> {
  const from = styles.indexOf(start);
  const block = from < 0 ? "" : styles.slice(from, styles.indexOf("}", from));
  return Object.fromEntries(
    [...block.matchAll(/--color-([\w-]+): ([^;]+);/g)].map(([, name, value]) => [name, value]),
  );
}

const shared = colors("@theme {");

/** The color of the head of a page: 30 % of the first one above the second one. */
function tint(above: string, below: string): string {
  const parts = [1, 3, 5].map((start) => {
    const [top = 0, bottom = 0] = [above, below].map((color) =>
      Number.parseInt(color.slice(start, start + 2), 16),
    );
    return Math.round(0.3 * top + 0.7 * bottom)
      .toString(16)
      .padStart(2, "0");
  });
  return `#${parts.join("")}`;
}

function luminance(color: string): number {
  const [red = 0, green = 0, blue = 0] = [1, 3, 5]
    .map((start) => Number.parseInt(color.slice(start, start + 2), 16) / 255)
    .map((value) => (value <= 0.04045 ? value / 12.92 : ((value + 0.055) / 1.055) ** 2.4));
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function contrast(one: string, other: string): number {
  const [light = 0, dark = 0] = [luminance(one), luminance(other)].sort((a, b) => b - a);
  return (light + 0.05) / (dark + 0.05);
}

it("has every color that a component puts behind something", () => {
  const used = globSync("src/**/*.tsx").flatMap((path) =>
    [...readFileSync(path, "utf8").matchAll(/\bbg-([a-z-]+)/g)].map(([, name]) => name),
  );
  expect(used).toContain("white");
  const known = [...Object.keys(shared), "current"]; // bg-current takes the color of the text
  expect(used.filter((name) => !(name && known.includes(name)))).toEqual([]);
});

describe.each(MASCOTS)("colors of $name", ({ key }) => {
  const own = colors(`[data-mascot="${key}"] {`);
  const color = (name: string): string => {
    const value = own[name] ?? shared[name] ?? "";
    return /^var\(--color-(.+)\)$/.exec(value)?.[1]
      ? color(value.slice("var(--color-".length, -1))
      : value;
  };

  it("are its own", () => {
    expect(Object.keys(own).length > 0).toBe(key !== "rias"); // Rias has the shared colors
  });

  it.each([
    ["on-accent", "accent"],
    ["paper", "accent-dark"],
    ["paper", "accent-ink"],
    ["accent-dark", "cream"],
    ["accent-dark", "paper"],
    ["accent-ink", "cream"],
    ["accent-ink", "tile"],
    ["ink", "tile"],
    ["ink", "accent-light"],
    ["alert", "paper"],
    ["link", "paper"],
  ])("let people read %s on %s", (text, ground) => {
    expect(contrast(color(text), color(ground))).toBeGreaterThanOrEqual(4.5);
  });

  it.each(["ink", "link", "alert", "accent-dark"])("let people read %s on a head", (text) => {
    const head = tint(color("tile"), color("paper"));
    expect(contrast(color(text), head)).toBeGreaterThanOrEqual(4.5);
  });

  it("let people see a bar that warns", () => {
    expect(contrast(color("warning"), color("paper"))).toBeGreaterThanOrEqual(3);
  });
});
