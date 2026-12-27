import { type DeleteByLink, InvalidLinkError } from "@/upload/deletion";

/** Accepts every code but "expired". */
export const fakeDelete: DeleteByLink = (code) =>
  new Promise((resolve, reject) => {
    setTimeout(() => {
      if (code === "expired") {
        reject(new InvalidLinkError());
      } else {
        resolve();
      }
    }, 600);
  });
