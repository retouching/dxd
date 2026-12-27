import "@/styles.css";
import { createRouter, RouterProvider } from "@tanstack/react-router";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { browserStore } from "@/account/store";
import { readAddresses } from "@/address";
import { createApi } from "@/api/api";
import { routeTree } from "@/routeTree.gen";

const { api, path } = readAddresses(document);
const router = createRouter({
  routeTree,
  basepath: path || "/",
  context: { api: createApi(api, browserStore) },
});

declare module "@tanstack/react-router" {
  interface Register {
    router: typeof router;
  }
}

const container = document.getElementById("root");
if (!container) {
  throw new Error("index.html has no #root element");
}
createRoot(container).render(
  <StrictMode>
    <RouterProvider router={router} />
  </StrictMode>,
);
