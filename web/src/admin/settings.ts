import type { Refusals } from "@/account/password";
import { readWhole, wholeMistake } from "@/admin/numbers";
import type { SiteSettings } from "@/admin/site";
import { readSize, SIZE_MISTAKE, type TypedSize, writeSize } from "@/upload/size";

const DAY = 86_400;
export const MOST_ANONYMOUS_DAYS = 7;
export const MOST_DAYS = 36_500;
export const MOST_UPLOADS = 1_000_000;
const MOST_TYPES = 500;
export const TYPES_MISTAKE = "Enter an extension such as exe, or a type such as image/png.";

type Kept = "registration_mode" | "anonymous_uploads" | "user_permanent_files";
type Size =
  | "anonymous_max_size"
  | "user_max_size"
  | "admin_max_size"
  | "total_storage"
  | "user_storage"
  | "anonymous_storage";
type Duration = "anonymous_max_duration" | "user_max_duration" | "admin_max_duration";

/** The blocked types as the form shows them, with what somebody typed after them. */
interface TypedTypes {
  chosen: readonly string[];
  text: string;
}

/** The settings as the form shows them, before their numbers are read. */
export type TypedSettings = Pick<SiteSettings, Kept> &
  Record<Size, TypedSize> &
  Record<Duration | "anonymous_upload_limit", string> & { blocked_types: TypedTypes };

export function writeSettings(settings: SiteSettings): TypedSettings {
  return {
    registration_mode: settings.registration_mode,
    anonymous_uploads: settings.anonymous_uploads,
    user_permanent_files: settings.user_permanent_files,
    anonymous_max_duration: String(settings.anonymous_max_duration / DAY),
    user_max_duration: String(settings.user_max_duration / DAY),
    admin_max_duration: String(settings.admin_max_duration / DAY),
    anonymous_max_size: writeSize(settings.anonymous_max_size),
    user_max_size: writeSize(settings.user_max_size),
    admin_max_size: writeSize(settings.admin_max_size),
    total_storage: writeSize(settings.total_storage),
    user_storage: writeSize(settings.user_storage),
    anonymous_storage: writeSize(settings.anonymous_storage),
    anonymous_upload_limit: String(settings.anonymous_upload_limit),
    blocked_types: { chosen: settings.blocked_types.toSorted(shortFirst), text: "" },
  };
}

/** Puts the extensions before the types, which are longer. */
function shortFirst(one: string, other: string): number {
  return Number(one.includes("/")) - Number(other.includes("/"));
}

/** Reads extensions such as "exe" and types such as "image/png", with spaces or commas between them. It writes them as the server does. */
export function readTypes(text: string): readonly string[] | undefined {
  const types = text
    .toLowerCase()
    .split(/[\s,]+/)
    .filter(Boolean)
    .map((type) => type.replace(/^\./, ""));
  const right = types.every((type) => /^[a-z\d]{1,16}$|^[\w.+-]+\/[\w.+-]+$/.test(type));
  return right ? [...new Set(types)] : undefined;
}

function sameItems(some: readonly string[], others: readonly string[]): boolean {
  return some.length === others.length && some.every((item) => others.includes(item));
}

interface ReadSettings {
  /** Only what is different from `before`. */
  changes: Partial<SiteSettings>;
  mistakes: Refusals<TypedSettings>;
}

/** Reads what somebody typed in the form of the settings. */
export function readSettings(typed: TypedSettings, before: SiteSettings): ReadSettings {
  const shown = writeSettings(before);
  const changes: Partial<SiteSettings> = {};
  const mistakes: Refusals<TypedSettings> = {};

  /** Keeps a value that changed, or says why it is wrong. */
  function take<Name extends keyof SiteSettings>(
    name: Name,
    value: SiteSettings[Name] | undefined,
    mistake: string,
    same = JSON.stringify(typed[name]) === JSON.stringify(shown[name]),
  ): void {
    if (same) {
      return;
    }
    if (value === undefined) {
      mistakes[name] = mistake;
    } else {
      changes[name] = value;
    }
  }

  const size = (name: Size, least: number): void => {
    const value = readSize(typed[name]);
    take(
      name,
      value !== null && value !== undefined && value < least ? undefined : value,
      SIZE_MISTAKE,
    );
  };
  const days = (name: Duration, most: number): void => {
    const value = readWhole(typed[name], 1, most);
    take(name, value && value * DAY, wholeMistake(1, most));
  };

  take("registration_mode", typed.registration_mode, "");
  take("anonymous_uploads", typed.anonymous_uploads, "");
  take("user_permanent_files", typed.user_permanent_files, "");
  days("anonymous_max_duration", MOST_ANONYMOUS_DAYS);
  days("user_max_duration", MOST_DAYS);
  days("admin_max_duration", MOST_DAYS);
  size("anonymous_max_size", 1);
  size("user_max_size", 1);
  size("admin_max_size", 1);
  size("total_storage", 0);
  size("user_storage", 0);
  size("anonymous_storage", 0);
  take(
    "anonymous_upload_limit",
    readWhole(typed.anonymous_upload_limit, 1, MOST_UPLOADS),
    wholeMistake(1, MOST_UPLOADS),
  );
  const { chosen, text } = typed.blocked_types;
  const last = readTypes(text); // what somebody typed without adding it
  const types = [...new Set([...chosen, ...(last ?? [])])];
  take(
    "blocked_types",
    last && types.length <= MOST_TYPES ? types : undefined,
    last ? `Keep ${MOST_TYPES} types at most.` : TYPES_MISTAKE,
    last !== undefined && sameItems(types, before.blocked_types),
  );
  return { changes, mistakes };
}
