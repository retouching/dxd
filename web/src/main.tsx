import "@/styles.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { browserStore } from "@/account/store";
import { readAddress } from "@/address";
import { createApi } from "@/api/api";
import { thisBrowser } from "@/router/browser";
import { createRouter } from "@/router/router";
import { Site } from "@/router/Site";

const container = document.getElementById("root");
if (!container) {
  throw new Error("index.html has no #root element");
}
const router = createRouter({
  api: createApi(readAddress(document, "dxd-api"), browserStore),
  browser: thisBrowser,
  base: readAddress(document, "dxd-path"),
});
createRoot(container).render(
  <StrictMode>
    <Site router={router} />
  </StrictMode>,
);
router.start().catch(() => {
  container.textContent = "The page did not load. Check your connection, then load it again.";
});
