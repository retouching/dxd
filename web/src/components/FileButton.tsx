import type { TargetedEvent, VNode } from "preact";
import { useRef } from "preact/hooks";
import { buttonLook } from "@/components/buttonLook";

interface FileButtonProps {
  /** Files are held over the page. */
  held: boolean;
  onFiles: (files: readonly File[]) => void;
}

export function FileButton({ held, onFiles }: FileButtonProps): VNode {
  const input = useRef<HTMLInputElement>(null);

  function choose({ currentTarget }: TargetedEvent<HTMLInputElement>): void {
    onFiles([...(currentTarget.files ?? [])]);
    currentTarget.value = ""; // so the same file can be chosen again
  }

  return (
    <>
      <button
        type="button"
        onClick={() => input.current?.click()}
        className={`${buttonLook("main")} pixel-16 grid min-h-14 w-full grid-cols-1 place-items-center px-4 py-3`}
      >
        <span className="w-even">
          {held ? (
            <>
              Drop the files<span className="max-[480px]:hidden"> to upload them</span>
            </>
          ) : (
            <>
              Choose files
              <span className="max-[480px]:hidden pointer-coarse:hidden"> or drop them here</span>
            </>
          )}
        </span>
      </button>
      <input
        ref={input}
        type="file"
        multiple
        hidden
        aria-label="Files to upload"
        onChange={choose}
      />
    </>
  );
}
