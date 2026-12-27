const SLOGAN = "kawaii·encrypted·file·hosting·dxd.moe·";
const RUNES_AROUND = 33;
const LAST_FILES = 3;

/** The text of the ring: the IDs of the last files, or the slogan before the first one. */
export function ringText(ids: readonly string[]): string {
  if (ids.length === 0) {
    return SLOGAN;
  }
  const text = ids
    .slice(0, LAST_FILES)
    .map((id) => `${id}·`)
    .join("");
  return text.repeat(Math.ceil(RUNES_AROUND / text.length));
}
