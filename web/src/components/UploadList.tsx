import { type ReactElement, useEffect, useRef, useState } from "react";
import { SmallButton } from "@/components/SmallButton";
import { extensionOf, formatDate, formatSize } from "@/upload/format";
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
  const deletable = uploads.some(
    ({ state }) => state.status === "done" && state.stored.deletion_url,
  );
  return (
    <div className="mt-5">
      <ul ref={list} aria-label="Uploads" className="grid">
        {uploads.map((upload) => (
          <Row key={upload.key} upload={upload} onRemove={() => onRemove(upload.key)} />
        ))}
      </ul>
      {deletable && (
        <p className="border-ink border-t-2 border-dotted pt-3">
          To delete a file later, copy its deletion link now. It is lost when you clear the file or
          leave this page.
        </p>
      )}
    </div>
  );
}

// The margin leaves room for the link, which comes when the upload ends.
function Row({ upload, onRemove }: { upload: Upload; onRemove: () => void }): ReactElement {
  const { name, state } = upload;
  const over = state.status === "done" || state.status === "failed";
  const remove = over ? "Clear" : "Cancel";
  return (
    <li className="border-ink grid scroll-mb-48 grid-cols-[auto_minmax(0,1fr)_auto] gap-x-3 border-t-2 border-dotted py-3">
      <Picture upload={upload} />
      <div>
        <p className="line-clamp-2 leading-6 font-bold wrap-anywhere" title={name}>
          {name}
        </p>
        <p className={state.status === "failed" ? "text-alert font-bold" : "tabular-nums"}>
          {describe(upload)}
        </p>
      </div>
      <div>
        <SmallButton onClick={onRemove} label={remove} name={`${remove} ${name}`} />
      </div>
      {state.status === "sending" && <Progress name={name} percent={percentOf(upload)} />}
      {state.status === "done" && <Links name={name} stored={state.stored} />}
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
      const time = end === null ? "permanent" : `online until ${formatDate(end)}`;
      return `${formatSize(stored)}, ${visibility}, ${time}`;
    }
  }
}

function Picture({ upload: { name, preview, state } }: { upload: Upload }): ReactElement {
  const [unreadable, setUnreadable] = useState(false);
  // The one of a file that is online goes down to the bottom of its link.
  const size =
    state.status === "done" ? "size-14 min-[480px]:row-span-2 min-[480px]:size-24" : "size-14";
  if (preview && !unreadable && state.status !== "failed") {
    return (
      <img
        src={preview}
        alt=""
        onError={() => setUnreadable(true)}
        className={`border-ink border-2 object-cover ${size}`}
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className={`border-ink bg-cream text-accent-ink grid grid-cols-1 place-items-center border-2 font-bold ${size}`}
    >
      <span className="w-even">{extensionOf(name)}</span>
    </span>
  );
}

function Progress({ name, percent }: { name: string; percent: number }): ReactElement {
  return (
    <div
      role="progressbar"
      aria-label={`Upload of ${name}`}
      aria-valuenow={percent}
      aria-valuemin={0}
      aria-valuemax={100}
      className="border-ink col-span-2 col-start-2 mt-1.5 flex h-5 overflow-hidden border-2 bg-white"
    >
      <span className="bg-accent marked" style={{ width: `${percent}%` }} />
      <span className="progress-edge w-6 shrink-0 forced-colors:hidden" />
    </div>
  );
}

function Links({ name, stored }: { name: string; stored: StoredFile }): ReactElement {
  return (
    <>
      <div className="border-ink col-span-full mt-2 grid border-2 bg-white min-[480px]:col-span-2 min-[480px]:col-start-2 min-[480px]:mt-auto min-[480px]:grid-cols-[minmax(0,1fr)_auto]">
        <a
          href={stored.url}
          target="_blank"
          rel="noopener noreferrer"
          className="text-link hover:text-accent-dark truncate px-3 py-2 underline pointer-coarse:py-3"
        >
          {stored.url.replace("https://", "")}
        </a>
        <CopyButton look="main" label="Copy" name={`Copy link of ${name}`} value={stored.url} />
      </div>
      {stored.deletion_url && (
        <div className="col-span-full min-[480px]:col-span-2 min-[480px]:col-start-2">
          <CopyButton
            look="text"
            label="Copy deletion link"
            name={`Copy deletion link of ${name}`}
            value={stored.deletion_url}
          />
        </div>
      )}
    </>
  );
}

const COPY_RESULTS = { copied: "Copied", refused: "Not copied" } as const;

const COPY_LOOKS = {
  main: "bevel border-ink bg-accent text-on-accent hover:bg-accent-dark hover:text-paper grid min-h-9 grid-cols-1 place-items-center border-t-2 font-bold min-[480px]:w-28 min-[480px]:border-t-0 min-[480px]:border-l-2 pointer-coarse:min-h-11",
  text: "text-link hover:text-accent-dark mt-1 min-h-7 underline forced-colors:border-2 forced-colors:px-2 pointer-coarse:min-h-11",
} as const;

interface CopyButtonProps {
  label: string;
  /** What a screen reader says before the copy. */
  name: string;
  value: string;
  look: keyof typeof COPY_LOOKS;
}

function CopyButton({ label, name, value, look }: CopyButtonProps): ReactElement {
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
        className={COPY_LOOKS[look]}
      >
        <span className="w-even">{result ? COPY_RESULTS[result] : label}</span>
      </button>
      <span role="status" className="sr-only">
        {result && COPY_RESULTS[result]}
      </span>
    </>
  );
}
