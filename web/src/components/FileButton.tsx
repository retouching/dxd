import { type ChangeEvent, type ReactElement, useRef } from "react";

interface FileButtonProps {
  /** Files are held over the page. */
  held: boolean;
  onFiles: (files: readonly File[]) => void;
}

export function FileButton({ held, onFiles }: FileButtonProps): ReactElement {
  const input = useRef<HTMLInputElement>(null);

  function choose({ target }: ChangeEvent<HTMLInputElement>): void {
    onFiles([...(target.files ?? [])]);
    target.value = ""; // so the same file can be chosen again
  }

  return (
    <>
      <button
        type="button"
        onClick={() => input.current?.click()}
        className="pixel-16 bevel border-ink bg-accent text-on-accent hover:bg-accent-dark hover:text-paper grid min-h-14 w-full grid-cols-1 place-items-center border-2 px-4 py-3 font-bold"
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
