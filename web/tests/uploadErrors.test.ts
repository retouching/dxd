// @vitest-environment node
import { readFileSync } from "node:fs";
import { expect, it } from "vitest";
import { PART_ERRORS, UPLOAD_ERRORS } from "@/pages/uploadErrors";

it("gives the errors of docs/api.md, with their status", () => {
  const docs = readFileSync(new URL("../../docs/api.md", import.meta.url), "utf8");
  for (const { code, status } of [...UPLOAD_ERRORS, ...PART_ERRORS]) {
    expect(docs).toContain(`| \`${code}\` | ${status} |`);
  }
});
