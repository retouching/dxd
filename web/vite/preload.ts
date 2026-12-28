import type { HtmlTagDescriptor, Plugin } from "vite";

const HOME = "/src/routes/index.tsx?";

/** Makes the first page load the scripts of the home page with the ones that start the site. Without it, browsers learn their names once the site runs. */
export function preload(): Plugin {
  return {
    name: "dxd-preload",
    apply: "build",
    transformIndexHtml: {
      order: "post",
      handler(html, { filename, bundle = {} }): HtmlTagDescriptor[] {
        if (!filename.endsWith("/index.html")) {
          return [];
        }
        const chunks = Object.values(bundle).filter((file) => file.type === "chunk");
        const names = new Set(
          chunks
            .filter(({ facadeModuleId }) => facadeModuleId?.includes(HOME))
            .map(({ fileName }) => fileName),
        );
        for (const name of names) {
          for (const next of chunks.find(({ fileName }) => fileName === name)?.imports ?? []) {
            names.add(next);
          }
        }
        return [...names]
          .filter((name) => !html.includes(name))
          .map((name) => ({
            tag: "link",
            attrs: { rel: "modulepreload", crossorigin: true, href: `./${name}` },
            injectTo: "head",
          }));
      },
    },
  };
}
