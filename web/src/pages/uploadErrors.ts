interface UploadError {
  code: string;
  status: number;
  text: string;
}

/** The errors that a program with an API key meets the most. docs/api.md lists all of them. */
export const UPLOAD_ERRORS: readonly UploadError[] = [
  { code: "unauthenticated", status: 401, text: "The key is missing, wrong or revoked." },
  {
    code: "validation_failed",
    status: 422,
    text: "An option is wrong. The list in data.errors says which one.",
  },
  {
    code: "permanent_files_disabled",
    status: 403,
    text: "This site does not keep files without an end date: add a duration.",
  },
  {
    code: "file_too_large",
    status: 413,
    text: "The file is over the maximum size, which is in data.limit.",
  },
  { code: "file_type_blocked", status: 422, text: "This site refuses this type of file." },
  { code: "file_infected", status: 422, text: "The antivirus found a threat in the file." },
  { code: "quota_exceeded", status: 403, text: "The account has no storage left." },
  { code: "upload_blocked", status: 403, text: "An admin blocked the uploads of the account." },
  {
    code: "rate_limited",
    status: 429,
    text: "Too many requests. The Retry-After header says how many seconds to wait.",
  },
  {
    code: "service_unavailable",
    status: 503,
    text: "A part of the server does not answer. Send the file again later.",
  },
];

/** The errors that only a file in parts can meet. */
export const PART_ERRORS: readonly UploadError[] = [
  {
    code: "upload_incomplete",
    status: 409,
    text: "Parts are missing. The list in data.missing has their numbers: send them, then finish again.",
  },
  {
    code: "upload_refused",
    status: 401,
    text: "The upload token is wrong, or its upload is finished, cancelled or too old.",
  },
];
