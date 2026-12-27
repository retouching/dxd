import { type ReactElement, useEffect, useState } from "react";
import { extensionOf, formatDate, formatSize } from "@/upload/format";
import type { StoredFile, Upload } from "@/upload/types";

interface UploadListProps {
  uploads: readonly Upload[];
  onRemove: (key: string) => void;
}

export function UploadList({ uploads, onRemove }: UploadListProps): ReactElement | null {
  if (uploads.length === 0) {
    return null;
  }
  const deletable = uploads.some(
    ({ state }) => state.status === "done" && state.stored.deletion_url,
  );
  return (
    <div className="mt-5">
      <ul aria-label="Uploads" className="grid">
        {uploads.map((upload) => (
          <Row key={upload.key} upload={upload} onRemove={() => onRemove(upload.key)} />
        ))}
      </ul>
      {deletable && (
        <p className="border-ink border-t-2 border-dotted pt-3">
          Deletion links are shown once. Copy them before you leave this page.
        </p>
      )}
    </div>
  );
}

function Row({ upload, onRemove }: { upload: Upload; onRemove: () => void }): ReactElement {
  const { name, state } = upload;
  const over = state.status === "done" || state.status === "failed";
  return (
    <li className="border-ink grid grid-cols-[3rem_minmax(0,1fr)] gap-x-3 border-t-2 border-dotted py-3">
      <Picture upload={upload} />
      <div className="min-w-0">
        <div className="flex items-start justify-between gap-3">
          <p className="truncate leading-6 font-bold" title={name}>
            {name}
          </p>
          <SmallButton
            onClick={onRemove}
            label={over ? "Hide" : "Cancel"}
            name={`${over ? "Hide" : "Cancel"} ${name}`}
          />
        </div>
        <Status upload={upload} />
      </div>
    </li>
  );
}

function Picture({ upload: { name, preview, state } }: { upload: Upload }): ReactElement {
  const [unreadable, setUnreadable] = useState(false);
  if (preview && !unreadable && state.status !== "failed") {
    return (
      <img
        src={preview}
        alt=""
        onError={() => setUnreadable(true)}
        className="border-ink size-12 border-2 object-cover"
      />
    );
  }
  return (
    <span
      aria-hidden="true"
      className="border-ink bg-cream text-accent-ink grid size-12 place-items-center border-2 font-bold"
    >
      <span className="w-even">{extensionOf(name)}</span>
    </span>
  );
}

function Status({ upload: { name, size, state } }: { upload: Upload }): ReactElement {
  switch (state.status) {
    case "waiting":
      return <p>{formatSize(size)}, waiting</p>;
    case "sending": {
      const percent = size === 0 ? 100 : Math.floor((100 * state.sent) / size);
      return (
        <>
          <p className="tabular-nums">
            {percent}% of {formatSize(size)}
          </p>
          <div
            role="progressbar"
            aria-label={`Upload of ${name}`}
            aria-valuenow={percent}
            aria-valuemin={0}
            aria-valuemax={100}
            className="border-ink mt-1.5 flex h-5 overflow-hidden border-2 bg-white"
          >
            <span className="bg-accent marked" style={{ width: `${percent}%` }} />
            <span className="progress-edge w-6 shrink-0 forced-colors:hidden" />
          </div>
        </>
      );
    }
    case "failed":
      return <p className="text-alert font-bold">{state.reason}</p>;
    case "done":
      return <Links name={name} stored={state.stored} />;
  }
}

function Links({ name, stored }: { name: string; stored: StoredFile }): ReactElement {
  return (
    <>
      <p>
        <a
          href={stored.url}
          target="_blank"
          rel="noopener noreferrer"
          className="text-link hover:text-accent-dark wrap-anywhere underline"
        >
          {stored.url}
        </a>
      </p>
      <p>
        {formatSize(stored.size)}, {stored.visibility},{" "}
        {stored.expires_at === null ? "permanent" : `online until ${formatDate(stored.expires_at)}`}
      </p>
      <div className="mt-2 flex flex-wrap gap-2">
        <CopyButton label="Copy link" name={`Copy link of ${name}`} value={stored.url} />
        {stored.deletion_url && (
          <CopyButton
            label="Copy deletion link"
            name={`Copy deletion link of ${name}`}
            value={stored.deletion_url}
          />
        )}
      </div>
    </>
  );
}

const COPY_RESULTS = { copied: "Copied", refused: "Not copied" } as const;

function CopyButton({
  label,
  name,
  value,
}: {
  label: string;
  name: string;
  value: string;
}): ReactElement {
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
      <SmallButton
        onClick={copy}
        label={result ? COPY_RESULTS[result] : label}
        name={result ? undefined : name}
      />
      <span role="status" className="sr-only">
        {result && COPY_RESULTS[result]}
      </span>
    </>
  );
}

interface SmallButtonProps {
  label: string;
  /** What a screen reader says, when the label is not enough. */
  name?: string | undefined;
  onClick: () => void;
}

function SmallButton({ label, name, onClick }: SmallButtonProps): ReactElement {
  return (
    <button
      type="button"
      onClick={onClick}
      aria-label={name}
      className="border-ink bg-tile bevel hover:bg-accent-light min-h-8 shrink-0 border-2 px-3 font-bold [--bevel-dark:var(--color-tile-dark)] [--bevel-light:var(--color-paper)] pointer-coarse:min-h-11"
    >
      {label}
    </button>
  );
}
