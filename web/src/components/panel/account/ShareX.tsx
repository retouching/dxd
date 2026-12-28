import type { VNode } from "preact";
import { useId, useLayoutEffect, useState } from "preact/hooks";
import type { AccountSettings, ApiKey } from "@/account/settings";
import { type ShareXOptions, shareXConfig } from "@/account/sharex";
import type { Account } from "@/account/types";
import { DurationSelect } from "@/components/DurationSelect";
import { Check } from "@/components/form/Check";
import { Secret } from "@/components/panel/account/Secret";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { Dialog } from "@/components/panel/Dialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { panelButton } from "@/components/panel/look";
import { usePanel } from "@/components/panel/panelContext";
import { defaultOptions } from "@/upload/options";

const QUESTION = "text-link hover:text-accent-dark underline pointer-coarse:min-h-10";

interface ShareXProps {
  settings: AccountSettings;
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Gives the config that ShareX opens, with the API key of the account. The first config creates the key. */
export function ShareX({ settings, onDone, onClose }: ShareXProps): VNode {
  const { account, confirmed, refresh } = usePanel();
  const { duration } = defaultOptions(account.limits);
  const [options, setOptions] = useState<ShareXOptions>({ duration, removeMetadata: false });
  const [key, setKey] = useState<ApiKey>();
  const [question, setQuestion] = useState<"replace" | "revoke">();
  const createKey = async (): Promise<void> => {
    setKey(await confirmed(settings.createKey));
    refresh();
  };

  if (key) {
    return <Config apiKey={key} options={options} onClose={onClose} />;
  }
  if (question === "replace") {
    return (
      <ConfirmDialog
        title="Replace the API key?"
        text="The current key stops working. ShareX needs the new config to send files again."
        button="Replace it"
        running="Replacing…"
        action={createKey}
        onClose={() => setQuestion(undefined)}
      />
    );
  }
  if (question === "revoke") {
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
        onClose={() => setQuestion(undefined)}
      />
    );
  }
  return (
    <FormDialog
      title="ShareX"
      text={
        <p>
          {account.api_key
            ? "The config holds the API key of your account, and you can download it again at any time. The files of ShareX are public."
            : "ShareX is a screenshot program for Windows. It sends files here with an API key, which can do nothing else. These files are public."}
        </p>
      }
      values={{}}
      send={account.api_key ? async () => setKey(await confirmed(settings.readKey)) : createKey}
      texts={
        account.api_key
          ? { button: "Get the config", running: "Loading…", failure: "The config did not load." }
          : { button: "Create a key", running: "Creating…", failure: "No key was created." }
      }
      onClose={onClose}
    >
      {() => (
        <>
          <Choices account={account} options={options} onChange={setOptions} />
          {account.api_key && (
            <div className="flex flex-wrap gap-x-4">
              <button type="button" onClick={() => setQuestion("replace")} className={QUESTION}>
                Replace the key
              </button>
              <button type="button" onClick={() => setQuestion("revoke")} className={QUESTION}>
                Revoke the key
              </button>
            </div>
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
function Choices({ account: { limits }, options, onChange }: ChoicesProps): VNode {
  const id = useId();
  return (
    <>
      <div className="grid gap-1">
        <label htmlFor={id} className="font-bold">
          Keep the files for
        </label>
        <DurationSelect
          id={id}
          limits={limits}
          value={options.duration}
          onChange={(duration) => onChange({ ...options, duration })}
        />
      </div>
      <Check
        label="Remove the metadata of images, videos and sounds"
        checked={options.removeMetadata}
        onChange={(removeMetadata) => onChange({ ...options, removeMetadata })}
      />
    </>
  );
}

interface ConfigProps {
  apiKey: ApiKey;
  options: ShareXOptions;
  onClose: () => void;
}

function Config({ apiKey, options, onClose }: ConfigProps): VNode {
  const [file, setFile] = useState<string>();
  // Before the display, so the link never appears without its address.
  useLayoutEffect(() => {
    const url = URL.createObjectURL(
      new Blob([shareXConfig(apiKey, options)], { type: "application/json" }),
    );
    setFile(url);
    return () => URL.revokeObjectURL(url);
  }, [apiKey, options]);
  return (
    <Dialog title="Your config is ready" onClose={onClose}>
      <div className="mt-2 grid gap-3">
        <p className="text-pretty">
          Download the config and open it with ShareX. Anyone who has it can send files as you.
        </p>
        <a {...(file && { href: file })} download="dxd.sxcu" className={panelButton("main")}>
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
