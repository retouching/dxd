// @vitest-environment node
import { fileURLToPath } from "node:url";
import { build, type Rolldown } from "vite";
import { beforeAll, expect, test } from "vitest";

let chunks: ReadonlyMap<string, Rolldown.OutputChunk>;

beforeAll(async () => {
  const root = fileURLToPath(new URL("..", import.meta.url));
  const built = await build({ root, logLevel: "error", build: { write: false } });
  if (!("output" in built)) {
    throw new Error("the build gives one output");
  }
  const scripts = built.output.filter((file) => file.type === "chunk");
  chunks = new Map(scripts.map((chunk) => [chunk.fileName, chunk]));
});

/** Returns the scripts that a file of the source loads before it runs. */
function loads(source: string): ReadonlySet<Rolldown.OutputChunk> {
  const start = chunks.values().find(({ facadeModuleId }) => facadeModuleId?.endsWith(source));
  if (!start) {
    throw new Error(`nothing starts with ${source}`);
  }
  const found = new Set([start]);
  for (const { imports } of found) {
    for (const name of imports) {
      const chunk = chunks.get(name);
      if (chunk) {
        found.add(chunk);
      }
    }
  }
  return found;
}

const packages = (scripts: ReadonlySet<Rolldown.OutputChunk>): ReadonlySet<string | undefined> =>
  new Set(
    [...scripts].flatMap(({ moduleIds }) =>
      moduleIds.map((id) => /.*\/node_modules\/((?:@[^/]+\/)?[^/]+)/.exec(id)?.[1]),
    ),
  );

test("the page of the private files loads no router", () => {
  expect(packages(loads("/index.html"))).toContain("@tanstack/react-router");
  expect(packages(loads("/private.html"))).toContain("react-dom");
  expect(packages(loads("/private.html"))).not.toContain("@tanstack/react-router");
  expect(packages(loads("/private.html"))).not.toContain("@tanstack/router-core");
});
