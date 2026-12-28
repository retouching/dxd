import { hasCode } from "@/api/errors";
import { requestFields } from "@/api/request";
import { FileMissingError, type SharedFiles } from "@/library/types";

/** The files that people open with a link. */
export function sharedFiles(address: string): SharedFiles {
  const urlOf = (id: string): string => `${address}/v1/files/${encodeURIComponent(id)}`;

  return {
    open: async (id, signal) => {
      try {
        const file = await requestFields("GET", urlOf(id), { signal });
        return {
          url: file.text("url"),
          name: file.text("name"),
          type: file.text("type"),
          size: file.number("size"),
          visibility: file.choice("visibility", ["public", "private"]),
          inline: file.flag("inline"),
        };
      } catch (error) {
        throw hasCode(error, "not_found") ? new FileMissingError() : error;
      }
    },
    unlock: async (id, password) =>
      (await requestFields("POST", `${urlOf(id)}/token`, { body: { password } })).text("url"),
  };
}
