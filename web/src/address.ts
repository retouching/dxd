/** Reads an address that dxd writes in the page: the API, the folder of the site in its domain (empty at the root), or the site. */
export function readAddress(page: Document, name: "dxd-api" | "dxd-path" | "dxd-site"): string {
  const content = page.querySelector(`meta[name="${name}"]`)?.getAttribute("content");
  if (content === null || content === undefined) {
    throw new Error(`the page has no ${name}`);
  }
  return content;
}
