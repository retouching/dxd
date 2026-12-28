import type { Api } from "@/api/api";

/** The options of a route that waits for its content. The page before it stays on the screen for 300 milliseconds at most, then a message says that it loads. The content is asked for again each time. */
export const WAITS = { pendingMs: 300, pendingMinMs: 0, gcTime: 0 } as const;

/** What the next page needs, so it is complete when it shows. The first page of a visit does not wait: it shows its mascot, then loads its content by itself. So does a page that the server refused, to say why. */
export async function beforePage<Value>(
  api: Api,
  load: () => Promise<Value>,
): Promise<Value | undefined> {
  if (!api.started()) {
    return undefined;
  }
  try {
    return await load();
  } catch {
    return undefined;
  }
}
