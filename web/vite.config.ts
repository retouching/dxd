import { fileURLToPath } from "node:url";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import react from "@vitejs/plugin-react";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";
import { chunks } from "./vite/chunks.ts";
import { compress } from "./vite/compress.ts";
import { preload } from "./vite/preload.ts";

const API = "http://localhost:8080/api"; // the one of dxd.example.toml
const PRIVATE = /^\/p\/[^/.]*(?=\?|$)/; // the addresses of private files, in the same place as in dxd.example.toml

/** Does what dxd does when it serves the site: it chooses the page and writes the addresses in it. "pnpm mock" also puts a mock in the place of the API. */
function devServer(mock: boolean): Plugin {
  return {
    name: "dxd-dev-server",
    apply: "serve",
    configureServer: ({ middlewares }) => {
      middlewares.use((request, _, next) => {
        request.url = request.url?.replace(PRIVATE, "/private.html");
        next();
      });
    },
    transformIndexHtml: (html) => ({
      html: html
        .replace("{{api}}", mock ? "/api" : API)
        .replace("{{path}}", "")
        .replace("{{site}}", "/"),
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
  // Relative addresses, because the site can be in a folder of its domain. dxd completes the ones of both pages.
  base: "./",
  plugins: [
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    react(),
    tailwindcss(),
    devServer(mode === "mock"),
    preload(),
    compress(),
  ],
  resolve: {
    alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) },
  },
  build: {
    assetsInlineLimit: 0, // no data: address, so the content policy can stay strict
    modulePreload: { polyfill: false }, // a browser without it loads the same files, later
    rolldownOptions: {
      input: ["index.html", "private.html"],
      output: { codeSplitting: { groups: chunks() } },
    },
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
    testTimeout: 30_000, // for a busy machine
    include: ["tests/**/*.test.{ts,tsx}"],
    clearMocks: true,
    restoreMocks: true,
    unstubGlobals: true,
  },
}));
