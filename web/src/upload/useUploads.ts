import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import { CaptchaRequiredError } from "@/captcha/required";
import { formatSize } from "@/upload/format";
import type { Send, StoredFile, Upload, UploadOptions, UploadState } from "@/upload/types";

interface Uploads {
  /** The last added first. */
  uploads: readonly Upload[];
  add: (files: readonly File[], options: UploadOptions) => void;
  /** Takes a file out of the list, and stops its upload if it still runs. */
  remove: (key: string) => void;
  /** Goes on with the uploads after a solved captcha. It only exists while they wait for one. */
  resume: (() => void) | undefined;
}

function describe(file: File, maxSize: number | null): Upload {
  const upload = { key: crypto.randomUUID(), name: file.name, size: file.size };
  if (maxSize !== null && file.size > maxSize) {
    const reason = `This file is larger than ${formatSize(maxSize)}, the maximum here.`;
    return { ...upload, state: { status: "failed", reason } };
  }
  return { ...upload, state: { status: "waiting" } };
}

/** Sends files one after the other, the first added first. */
export function useUploads(send: Send, maxSize: number | null): Uploads {
  const [uploads, setUploads] = useState<readonly Upload[]>([]);
  const [resume, setResume] = useState<() => void>();
  const queue = useRef(Promise.resolve());
  const controllers = useRef(new Map<string, AbortController>());

  useEffect(() => {
    const held = controllers.current;
    return () => {
      for (const controller of held.values()) {
        controller.abort();
      }
      held.clear();
    };
  }, []);

  const waitForCaptcha = useCallback(async (signal: AbortSignal): Promise<void> => {
    try {
      await new Promise<void>((resolve, reject) => {
        setResume(() => resolve);
        signal.addEventListener("abort", () => reject(signal.reason));
      });
    } finally {
      setResume(undefined);
    }
  }, []);

  const add = useCallback(
    (files: readonly File[], options: UploadOptions): void => {
      async function run(key: string, file: File, signal: AbortSignal): Promise<void> {
        const update = (state: UploadState): void =>
          setUploads((list) =>
            list.map((upload) => (upload.key === key ? { ...upload, state } : upload)),
          );
        const progress = (sent: number): void => update({ status: "sending", sent });
        async function store(): Promise<StoredFile> {
          progress(0);
          try {
            return await send(file, options, progress, signal, () =>
              update({ status: "scanning" }),
            );
          } catch (error) {
            if (!(error instanceof CaptchaRequiredError)) {
              throw error;
            }
          }
          update({ status: "waiting" });
          await waitForCaptcha(signal);
          return store();
        }
        if (signal.aborted) {
          return;
        }
        try {
          update({ status: "done", stored: await store() });
        } catch (error) {
          if (!signal.aborted) {
            const reason =
              error instanceof Error ? error.message : "The upload stopped. Add the file again.";
            update({ status: "failed", reason });
          }
        }
      }

      const added = files.map((file) => {
        const upload = describe(file, maxSize);
        if (upload.state.status === "waiting") {
          const controller = new AbortController();
          controllers.current.set(upload.key, controller);
          queue.current = queue.current.then(() => run(upload.key, file, controller.signal));
        }
        return upload;
      });
      setUploads((list) => [...added.toReversed(), ...list]);
    },
    [send, maxSize, waitForCaptcha],
  );

  const remove = useCallback((key: string): void => {
    controllers.current.get(key)?.abort();
    controllers.current.delete(key);
    setUploads((list) => list.filter((upload) => upload.key !== key));
  }, []);

  return { uploads, add, remove, resume };
}
