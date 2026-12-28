// @vitest-environment node
import { fileURLToPath } from "node:url";
import { brotliDecompressSync } from "node:zlib";
import { build, type Rolldown } from "vite";
import { beforeAll, expect, test } from "vitest";

let files: Rolldown.RolldownOutput["output"];

beforeAll(async () => {
  const root = fileURLToPath(new URL("..", import.meta.url));
  const built = await build({ root, logLevel: "error", build: { write: false } });
  if (!("output" in built)) {
    throw new Error("the build gives one output");
  }
  files = built.output;
});

function read(page: string): string {
  const html = files.find(({ fileName }) => fileName === page);
  if (html?.type !== "asset") {
    throw new Error(`the build gives no ${page}`);
  }
  return String(html.source);
}

/** Returns the scripts that a built page starts with, then the ones of routes, with everything they need. */
function loads(page: string, ...routes: readonly string[]): readonly Rolldown.OutputChunk[] {
  const chunks = files.filter((file) => file.type === "chunk");
  const starts = [...read(page).matchAll(/<script[^>]+src="\.\/([^"]+)"/g)].map(([, name]) => name);
  const found = new Set(
    chunks.filter(
      ({ fileName, facadeModuleId }) =>
        starts.includes(fileName) ||
        routes.some((route) => facadeModuleId?.includes(`/src/routes/${route}.tsx?`)),
    ),
  );
  for (const { imports } of found) {
    for (const chunk of chunks.filter(({ fileName }) => imports.includes(fileName))) {
      found.add(chunk);
    }
  }
  return [...found];
}

const packages = (scripts: readonly Rolldown.OutputChunk[]): ReadonlySet<string | undefined> =>
  new Set(
    scripts.flatMap(({ moduleIds }) =>
      moduleIds.map((id) => /.*\/node_modules\/((?:@[^/]+\/)?[^/]+)/.exec(id)?.[1]),
    ),
  );

test("the page of the private files loads no router", () => {
  expect(packages(loads("index.html"))).toContain("@tanstack/react-router");
  expect(packages(loads("private.html"))).toContain("react-dom");
  expect(packages(loads("private.html"))).not.toContain("@tanstack/react-router");
  expect(packages(loads("private.html"))).not.toContain("@tanstack/router-core");
});

test.each([
  { page: "the home page", routes: ["index"] },
  { page: "the login page", routes: ["login"] },
  { page: "the page of an album", routes: ["album.$album"] },
  { page: "the page with the files of an account", routes: ["_panel", "_panel/files"] },
  { page: "the page of the settings", routes: ["_panel", "_panel/admin", "_panel/admin.settings"] },
])("$page loads a few scripts", ({ routes }) => {
  const scripts = loads("index.html", ...routes).map(({ name }) => name);

  expect(scripts).toEqual(expect.arrayContaining(["react", "base", "site"]));
  expect(scripts.length).toBeGreaterThan(loads("index.html").length);
  expect(scripts.length).toBeLessThanOrEqual(12);
  expect(scripts.includes("panel")).toBe(routes.includes("_panel"));
});

test("the first page asks at once for every script of the home page", () => {
  for (const { fileName } of loads("index.html", "index")) {
    expect(read("index.html")).toContain(`="./${fileName}"`);
  }
  for (const { fileName } of loads("private.html")) {
    expect(read("private.html")).toContain(`="./${fileName}"`);
  }
  expect(read("private.html")).not.toContain("/site-");
});

test("every script and style has the same copy in Brotli", () => {
  const texts = files.filter(({ fileName }) => /\.(?:js|css)$/.test(fileName));
  const content = (file: Rolldown.OutputChunk | Rolldown.OutputAsset): Buffer =>
    Buffer.from(file.type === "chunk" ? file.code : file.source);

  expect(texts.length).toBeGreaterThan(20);
  for (const text of texts) {
    const copy = files.find(({ fileName }) => fileName === `${text.fileName}.br`);
    expect(copy && brotliDecompressSync(content(copy)).equals(content(text))).toBe(true);
  }
  expect(files.some(({ fileName }) => fileName.endsWith(".html.br"))).toBe(false);
});
