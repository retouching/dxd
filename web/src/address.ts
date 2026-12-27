interface Addresses {
  /** Address of the API. */
  api: string;
  /** Folder of the site in its domain, empty at the root. */
  path: string;
}

/** Reads the addresses that dxd writes in index.html. */
export function readAddresses(page: Document): Addresses {
  const read = (name: string): string => {
    const content = page.querySelector(`meta[name="${name}"]`)?.getAttribute("content");
    if (content === null || content === undefined) {
      throw new Error(`index.html has no ${name}`);
    }
    return content;
  };
  return { api: read("dxd-api"), path: read("dxd-path") };
}
