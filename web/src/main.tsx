import "@/styles.css";
import { render } from "preact";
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
render(<Site router={router} />, container);
router.start().catch(() => {
  container.textContent = "The page did not load. Check your connection, then load it again.";
});
