import { type ReactElement, useEffect, useRef, useState } from "react";
import { buttonLook } from "@/components/buttonLook";
import { formatDate, formatSize } from "@/upload/format";
import type { StoredFile, Upload } from "@/upload/types";

interface UploadListProps {
  uploads: readonly Upload[];
  onRemove: (key: string) => void;
}

export function UploadList({ uploads, onRemove }: UploadListProps): ReactElement | null {
  const list = useRef<HTMLUListElement>(null);
  const known = useRef(uploads.length);
  useEffect(() => {
    if (uploads.length > known.current) {
      list.current?.firstElementChild?.scrollIntoView({ block: "nearest" });
    }
    known.current = uploads.length;
  }, [uploads.length]);

  if (uploads.length === 0) {
    return null;
  }
  const clearable = uploads.length > 1 && uploads.every(isOver);
  return (
    <div className="mt-5">
      <ul ref={list} aria-label="Uploads" className="grid">
        {uploads.map((upload) => (
          <Row key={upload.key} upload={upload} onRemove={() => onRemove(upload.key)} />
        ))}
      </ul>
      {clearable && (
        <p className="border-ink border-t-2 border-dotted pt-2 text-right">
          <button
            type="button"
            onClick={() => {
              for (const { key } of uploads) {
                onRemove(key);
              }
            }}
            className="text-link hover:text-accent-dark min-h-7 underline forced-colors:border-2 forced-colors:px-2 pointer-coarse:min-h-11"
          >
            Clear the list
          </button>
        </p>
      )}
    </div>
  );
}

function isOver({ state }: Upload): boolean {
  return state.status === "done" || state.status === "failed";
}

// The margin leaves room for the buttons, which come when the upload ends.
function Row({ upload, onRemove }: { upload: Upload; onRemove: () => void }): ReactElement {
  const { name, state } = upload;
  return (
    <li className="border-ink grid scroll-mb-16 grid-cols-[minmax(0,1fr)_auto] gap-x-3 border-t-2 border-dotted py-3">
      {state.status === "done" ? (
        <Stored name={name} url={state.stored.url} details={describe(upload)} />
      ) : (
        <div>
          <p className="line-clamp-2 font-bold wrap-anywhere" title={name}>
            {name}
          </p>
          <p className={state.status === "failed" ? "text-alert font-bold" : "tabular-nums"}>
            {describe(upload)}
          </p>
        </div>
      )}
      <button
        type="button"
        onClick={onRemove}
        aria-label={isOver(upload) ? `Remove ${name} from the list` : `Cancel ${name}`}
        title={isOver(upload) ? "Remove from the list" : "Cancel"}
        className={`${buttonLook("other")} grid size-8 place-items-center pointer-coarse:size-11`}
      >
        <span aria-hidden="true" className="pixel-cross size-2.5" />
      </button>
      {state.status === "sending" && <Progress name={name} percent={percentOf(upload)} />}
      {state.status === "done" && <Actions name={name} stored={state.stored} />}
    </li>
  );
}

function percentOf({ size, state }: Upload): number {
  const sent = state.status === "sending" ? state.sent : 0;
  return size === 0 ? 100 : Math.floor((100 * sent) / size);
}

function describe(upload: Upload): string {
  const { size, state } = upload;
  switch (state.status) {
    case "waiting":
      return `${formatSize(size)}, waiting`;
    case "sending":
      return `${percentOf(upload)}% of ${formatSize(size)}`;
    case "failed":
      return state.reason;
    case "done": {
      const { size: stored, visibility, expires_at: end } = state.stored;
      const time = end === null ? "permanent" : `until ${formatDate(end)}`;
      return `${formatSize(stored)}, ${visibility}, ${time}`;
    }
  }
}

function Progress({ name, percent }: { name: string; percent: number }): ReactElement {
  return (
    <div
      role="progressbar"
      aria-label={`Upload of ${name}`}
      aria-valuenow={percent}
      aria-valuemin={0}
      aria-valuemax={100}
      className="border-ink col-span-full mt-2 flex h-5 overflow-hidden border-2 bg-white"
    >
      <span className="bg-accent marked" style={{ width: `${percent}%` }} />
      <span className="progress-edge w-6 shrink-0 forced-colors:hidden" />
    </div>
  );
}

interface StoredProps {
  name: string;
  url: string;
  details: string;
}

function Stored({ name, url, details }: StoredProps): ReactElement {
  return (
    <div>
      <a
        href={url}
        target="_blank"
        rel="noopener noreferrer"
        className="text-link hover:text-accent-dark block truncate font-bold underline"
      >
        {url.replace("https://", "")}
      </a>
      <p className="flex flex-wrap gap-x-1.5">
        <span className="w-full truncate min-[480px]:w-auto min-[480px]:max-w-full" title={name}>
          {name}
          <span className="max-[479px]:hidden">,</span>
        </span>
        <span>{details}</span>
      </p>
    </div>
  );
}

const ACTION =
  "grid min-h-8 grid-cols-1 place-items-center min-[480px]:w-28 pointer-coarse:min-h-11";

function Actions({ name, stored }: { name: string; stored: StoredFile }): ReactElement {
  return (
    <div className="col-span-full mt-2.5 grid grid-cols-2 gap-2 min-[480px]:flex">
      <CopyButton label="Copy link" name={`Copy link of ${name}`} value={stored.url} />
      {stored.deletion_url && (
        <a
          href={stored.deletion_url}
          target="_blank"
          rel="noopener noreferrer"
          aria-label={`Delete file ${name}`}
          className={`${buttonLook("other")} ${ACTION}`}
        >
          <span className="w-even">Delete file</span>
        </a>
      )}
    </div>
  );
}

const COPY_RESULTS = { copied: "Copied", refused: "Not copied" } as const;

interface CopyButtonProps {
  label: string;
  /** What a screen reader says before the copy. */
  name: string;
  value: string;
}

function CopyButton({ label, name, value }: CopyButtonProps): ReactElement {
  const [result, setResult] = useState<keyof typeof COPY_RESULTS>();
  useEffect(() => {
    if (!result) {
      return;
    }
    const timer = setTimeout(() => setResult(undefined), 2000);
    return () => clearTimeout(timer);
  }, [result]);

  async function copy(): Promise<void> {
    try {
      await navigator.clipboard.writeText(value);
      setResult("copied");
    } catch {
      setResult("refused"); // the browser can refuse access to the clipboard
    }
  }

  return (
    <>
      <button
        type="button"
        onClick={copy}
        aria-label={result ? undefined : name}
        className={`${buttonLook("main")} ${ACTION}`}
      >
        <span className="w-even">{result ? COPY_RESULTS[result] : label}</span>
      </button>
      <span role="status" className="sr-only">
        {result && COPY_RESULTS[result]}
      </span>
    </>
  );
}
