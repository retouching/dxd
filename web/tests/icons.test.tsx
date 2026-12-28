import { render } from "@testing-library/preact";
import { describe, expect, it } from "vitest";
import { Icon } from "@/components/Icon";
import { type IconName, outline } from "@/components/icons";

const NAMES: readonly IconName[] = [
  "lock",
  "play",
  "image",
  "sound",
  "text",
  "box",
  "more",
  "copy",
  "tick",
  "cross",
  "before",
  "after",
];

describe("outline", () => {
  it.each(NAMES)("puts the icon %s in the middle of its square", (name) => {
    const places = [...outline(name).matchAll(/M(\d+) (\d+)h/g)];
    for (const axis of [1, 2]) {
      const values = places.map((place) => Number(place[axis]));
      const before = Math.min(...values);
      const after = 11 - Math.max(...values);
      expect(before).toBeGreaterThanOrEqual(0);
      expect(after - before).toBeOneOf([0, 1]);
    }
  });
});

describe("Icon", () => {
  it("has sharp edges", () => {
    const { container } = render(<Icon name="lock" />);
    expect(container.querySelector("svg")).toHaveAttribute("shape-rendering", "crispEdges");
  });
});
