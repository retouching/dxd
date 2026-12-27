// The rules of the server for names. docs/api.md describes them.

// Control characters, and the ones that change the direction of the text around them.
const HIDDEN = /[\p{Cc}\u202A-\u202E\u2066-\u2069]/u;
const HAS_HIDDEN = "This name has characters that nobody can see. Type it again.";

export function checkFileName(name: string): string | undefined {
  const size = new TextEncoder().encode(name).length;
  if (size === 0) {
    return "Enter a name.";
  }
  if (size > 255) {
    return "This name is too long.";
  }
  if (/[/\\]/.test(name)) {
    return "A name cannot have / or \\ in it.";
  }
  if (HIDDEN.test(name)) {
    return HAS_HIDDEN;
  }
  return /[.\s]$/.test(name) ? "A name cannot end with a dot or a space." : undefined;
}

export function checkAlbumName(name: string): string | undefined {
  if (name.trim() === "") {
    return "Enter a name.";
  }
  if (HIDDEN.test(name)) {
    return HAS_HIDDEN;
  }
  return [...name].length > 100 ? "Use at most 100 characters." : undefined;
}
