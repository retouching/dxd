import { expect, it } from "vitest";
import { readAddress } from "@/address";

function page(head: string): Document {
  return new DOMParser().parseFromString(`<head>${head}</head>`, "text/html");
}

it("reads the addresses that dxd writes in the page", () => {
  const head = page(
    `<meta name="dxd-api" content="https://api.example.com"><meta name="dxd-path" content="">`,
  );
  expect(readAddress(head, "dxd-api")).toBe("https://api.example.com");
  expect(readAddress(head, "dxd-path")).toBe("");
  expect(() => readAddress(head, "dxd-site")).toThrow("the page has no dxd-site");
});
