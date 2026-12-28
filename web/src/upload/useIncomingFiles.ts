import { useEffect, useState } from "preact/hooks";
import { useLatest } from "@/library/useLatest";

/** Takes the files dropped or pasted anywhere on the page. It tells whether some are held over it. */
export function useIncomingFiles(
  enabled: boolean,
  onFiles: (files: readonly File[]) => void,
): boolean {
  const [held, setHeld] = useState(false);
  const receive = useLatest((list: FileList | undefined) => {
    if (list?.length) {
      onFiles([...list]);
    }
  });

  useEffect(() => {
    if (!enabled) {
      return;
    }
    const controller = new AbortController();
    const { signal } = controller;
    const hasFiles = (event: DragEvent): boolean =>
      event.dataTransfer?.types.includes("Files") ?? false;
    window.addEventListener(
      "dragover",
      (event) => {
        if (hasFiles(event)) {
          event.preventDefault(); // without this, the browser opens the file
          setHeld(true);
        }
      },
      { signal },
    );
    window.addEventListener(
      "dragleave",
      (event) => {
        // relatedTarget is empty when the pointer leaves the window, not when it enters another element.
        if (!event.relatedTarget) {
          setHeld(false);
        }
      },
      { signal },
    );
    window.addEventListener(
      "drop",
      (event) => {
        if (hasFiles(event)) {
          event.preventDefault();
          receive(event.dataTransfer?.files);
        }
        setHeld(false);
      },
      { signal },
    );
    window.addEventListener("paste", (event) => receive(event.clipboardData?.files), { signal });
    return () => {
      controller.abort();
      setHeld(false);
    };
  }, [enabled, receive]);

  return held;
}
