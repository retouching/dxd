import { type ReactElement, useEffect, useId, useState } from "react";
import type { AccountSettings, ApiKey } from "@/account/settings";
import { type ShareXOptions, shareXConfig } from "@/account/sharex";
import type { Account } from "@/account/types";
import { Secret } from "@/components/panel/account/Secret";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { Dialog } from "@/components/panel/Dialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { panelButton } from "@/components/panel/look";
import { usePanel } from "@/components/panel/panelContext";
import { durations, formatDuration } from "@/upload/format";
import { defaultOptions } from "@/upload/options";

const FOREVER = "forever";

interface ShareXProps {
  settings: AccountSettings;
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Creates the API key of the account with the config that ShareX opens. */
export function ShareX({ settings, onDone, onClose }: ShareXProps): ReactElement {
  const { account, confirmed, refresh } = usePanel();
  const { duration } = defaultOptions(account.limits);
  const [options, setOptions] = useState<ShareXOptions>({ duration, removeMetadata: false });
  const [key, setKey] = useState<ApiKey>();
  const [revoking, setRevoking] = useState(false);

  if (key) {
    return <NewKey apiKey={key} options={options} onClose={onClose} />;
  }
  if (revoking) {
    return (
      <ConfirmDialog
        title="Revoke the API key?"
        text="ShareX cannot send files here any more. The files that it sent stay online."
        button="Revoke it"
        running="Revoking…"
        action={async () => {
          await confirmed(settings.revokeKey);
          refresh();
          onDone("The API key is revoked.");
        }}
        onClose={() => setRevoking(false)}
      />
    );
  }
  return (
    <FormDialog
      title="ShareX"
      text={
        <p>
          {account.api_key
            ? "A new API key replaces the current one, which stops working. The files of ShareX are public."
            : "ShareX is a screenshot program for Windows. It sends files here with an API key, which can do nothing else. These files are public."}
        </p>
      }
      values={{}}
      send={async () => {
        setKey(await confirmed(settings.createKey));
        refresh();
      }}
      texts={{ button: "Create a key", running: "Creating…", failure: "No key was created." }}
      onClose={onClose}
    >
      {() => (
        <>
          <Choices account={account} options={options} onChange={setOptions} />
          {account.api_key && (
            <button
              type="button"
              onClick={() => setRevoking(true)}
              className="text-link hover:text-accent-dark justify-self-start underline pointer-coarse:min-h-10"
            >
              Revoke the current key
            </button>
          )}
        </>
      )}
    </FormDialog>
  );
}

interface ChoicesProps {
  account: Account;
  options: ShareXOptions;
  onChange: (options: ShareXOptions) => void;
}

/** What applies to every file that ShareX sends. */
function Choices({ account: { limits }, options, onChange }: ChoicesProps): ReactElement {
  const id = useId();
  return (
    <>
      <div className="grid gap-1">
        <label htmlFor={id} className="font-bold">
          Keep the files for
        </label>
        <select
          id={id}
          value={options.duration ?? FOREVER}
          onChange={({ target: { value } }) =>
            onChange({ ...options, duration: value === FOREVER ? null : Number(value) })
          }
          className="pixel-16 field arrow w-full pl-3"
        >
          {durations(limits.min_duration, limits.max_duration).map((duration) => (
            <option key={duration} value={duration}>
              {formatDuration(duration)}
            </option>
          ))}
          {limits.permanent && <option value={FOREVER}>No end date</option>}
        </select>
      </div>
      <label className="flex items-center gap-2 py-1 pointer-coarse:min-h-10">
        <input
          type="checkbox"
          checked={options.removeMetadata}
          onChange={({ target }) => onChange({ ...options, removeMetadata: target.checked })}
          className="box"
        />
        Remove the metadata of images, videos and sounds
      </label>
    </>
  );
}

interface NewKeyProps {
  apiKey: ApiKey;
  options: ShareXOptions;
  onClose: () => void;
}

function NewKey({ apiKey, options, onClose }: NewKeyProps): ReactElement {
  const [file, setFile] = useState<string>();
  useEffect(() => {
    const url = URL.createObjectURL(
      new Blob([shareXConfig(apiKey, options)], { type: "application/json" }),
    );
    setFile(url);
    return () => URL.revokeObjectURL(url);
  }, [apiKey, options]);
  return (
    <Dialog title="Your API key is ready" onClose={onClose}>
      <div className="mt-2 grid gap-3">
        <p className="text-pretty">
          Download the config and open it with ShareX. The site does not show this key again.
        </p>
        <a href={file} download="dxd.sxcu" className={panelButton("main")}>
          Download the config
        </a>
        <Secret name="key" value={apiKey.key} />
        <button type="button" onClick={onClose} className={panelButton("other")}>
          Close
        </button>
      </div>
    </Dialog>
  );
}
