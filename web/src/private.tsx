import "@/styles.css";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { readAddress } from "@/address";
import { sharedFiles } from "@/api/sharedFiles";
import { HomeLink } from "@/components/homeLink";
import { PrivateFile } from "@/components/private/PrivateFile";
import { readFileId } from "@/library/fileId";
import { chooseMascot } from "@/mascots";

// The page of the address of the private files. It has no router: this address has no other page.

const container = document.getElementById("root");
if (!container) {
  throw new Error("private.html has no #root element");
}
const site = readAddress(document, "dxd-site");
const mascot = new URLSearchParams(window.location.search).get("mascot");
createRoot(container).render(
  <StrictMode>
    <HomeLink value={(props) => <a href={site} {...props} />}>
      <PrivateFile
        mascot={chooseMascot(mascot ?? undefined)}
        files={sharedFiles(readAddress(document, "dxd-api"))}
        id={readFileId(window.location.pathname)}
      />
    </HomeLink>
  </StrictMode>,
);
