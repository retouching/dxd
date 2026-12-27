import { readFile, readMissing, type StartedUpload } from "@/api/answers";
import { hasCode } from "@/api/errors";
import { requestFields, sendBytes } from "@/api/request";
import { retry } from "@/api/retry";
import type { StoredFile } from "@/upload/types";

const ROUNDS = 3;

interface Transfer {
  /** The address of this upload. */
  url: string;
  upload: StartedUpload;
  file: File;
  progress: (sent: number) => void;
  signal: AbortSignal;
}

/** Sends every part of a file, several at once, then ends the upload. */
export async function transfer(options: Transfer): Promise<StoredFile> {
  const { url, upload, signal } = options;
  const sendParts = partSender(options);
  let missing = Array.from({ length: upload.partCount }, (_, index) => index + 1);
  for (let round = 1; ; round++) {
    await sendParts(missing);
    try {
      const complete = (): ReturnType<typeof requestFields> =>
        requestFields("POST", `${url}/complete`, { token: upload.token, signal });
      return readFile(await retry(complete, signal));
    } catch (error) {
      if (round === ROUNDS || !hasCode(error, "upload_incomplete") || !error.data) {
        throw error;
      }
      missing = readMissing(error.data);
    }
  }
}

function partSender({
  url,
  upload,
  file,
  progress,
  signal,
}: Transfer): (numbers: readonly number[]) => Promise<void> {
  const { token, partSize, parallelParts } = upload;
  const sent = new Map<number, number>();

  function report(number: number, bytes: number): void {
    sent.set(number, bytes);
    progress(sent.values().reduce((total, part) => total + part, 0));
  }

  return async (numbers) => {
    const waiting = [...numbers];
    const failure = new AbortController();
    const running = AbortSignal.any([signal, failure.signal]);

    async function work(): Promise<void> {
      for (let number = waiting.shift(); number !== undefined; number = waiting.shift()) {
        const part = number;
        const bytes = file.slice((part - 1) * partSize, part * partSize);
        const send = (): Promise<void> =>
          sendBytes(`${url}/parts/${part}`, {
            token,
            bytes,
            signal: running,
            progress: (count) => report(part, Math.min(count, bytes.size)),
          });
        await retry(send, running);
        report(part, bytes.size);
      }
    }

    try {
      await Promise.all(Array.from({ length: parallelParts }, work));
    } catch (error) {
      failure.abort(); // the other parts are useless without this one
      throw error;
    }
  };
}
