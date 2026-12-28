/** The ID at the end of the address of a private file, or an empty text when it has none. */
export function readFileId(path: string): string {
  return /\/([a-z0-9]+)$/.exec(path)?.[1] ?? "";
}
