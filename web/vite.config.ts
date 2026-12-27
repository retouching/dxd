import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";

const API = "http://localhost:8080/api"; // the one of dxd.example.toml

/** Does what dxd does when it serves the site: it writes the addresses in the page. "pnpm mock" also puts a mock in the place of the API. */
function devServer(mock: boolean): Plugin {
  return {
    name: "dxd-dev-server",
    apply: "serve",
    transformIndexHtml: (html) => ({
      html: html.replace("{{api}}", mock ? "/api" : API).replace("{{path}}", ""),
      tags: mock
        ? [
            {
              tag: "script",
              attrs: { type: "module", src: "/mock/browser.ts" },
              injectTo: "head-prepend",
            },
          ]
        : [],
    }),
  };
}

export default defineConfig(({ mode }) => ({
  // Relative addresses, because the site can be in a folder of its domain. dxd completes the ones of index.html.
  base: "./",
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    tailwindcss(),
    devServer(mode === "mock"),
  ],
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  build: {
    assetsInlineLimit: 0, // no data: address, so the content policy can stay strict
    license: { fileName: "licenses.md" },
  },
  test: {
    environment: "happy-dom",
    environmentOptions: {
      // The script of a captcha never loads. The tests answer in its place.
      happyDOM: {
        settings: { disableJavaScriptFileLoading: true, handleDisabledFileLoadingAsSuccess: true },
      },
    },
    setupFiles: ["./tests/setup.ts"],
    include: ["tests/**/*.test.{ts,tsx}"],
    clearMocks: true,
    restoreMocks: true,
    unstubGlobals: true,
  },
}));
