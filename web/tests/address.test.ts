import { expect, it } from "vitest";
import { readAddresses } from "@/address";

function page(head: string): Document {
  return new DOMParser().parseFromString(`<head>${head}</head>`, "text/html");
}

it("reads the addresses that dxd writes in the page", () => {
  const api = `<meta name="dxd-api" content="https://api.example.com">`;
  expect(readAddresses(page(`${api}<meta name="dxd-path" content="">`))).toEqual({
    api: "https://api.example.com",
    path: "",
  });
  expect(() => readAddresses(page(api))).toThrow("index.html has no dxd-path");
});
