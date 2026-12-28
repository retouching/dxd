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
import { Link } from "@/router/Link";
import { defaultOptions } from "@/upload/options";

const QUESTION = "text-link hover:text-accent-dark underline pointer-coarse:min-h-10";

interface ApiKeyWindowProps {
  settings: AccountSettings;
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Creates the API key of the account, shows it, replaces it and revokes it. */
export function ApiKeyWindow({ settings, onDone, onClose }: ApiKeyWindowProps): VNode {
  const { account, confirmed, refresh } = usePanel();
  const [key, setKey] = useState<ApiKey>();
  const [question, setQuestion] = useState<"replace" | "revoke">();
  const createKey = async (): Promise<void> => {
    setKey(await confirmed(settings.createKey));
    refresh();
  };

  if (key) {
    return <KeyAndConfig apiKey={key} account={account} onClose={onClose} />;
  }
  if (question === "replace") {
    return (
      <ConfirmDialog
        title="Replace the API key?"
        text="The current key stops working. ShareX and your other programs need the new one to send files again."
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
        text="ShareX and your other programs cannot send files here any more. The files that they sent stay online."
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
      title="API key"
      text={
        <p>
          {account.api_key
            ? "ShareX and other programs send files here with this key, as you. It can do nothing else. "
            : "ShareX and other programs can send files here with a key, as you. It can do nothing else. "}
          <HowToUse />
        </p>
      }
      values={{}}
      send={account.api_key ? async () => setKey(await confirmed(settings.readKey)) : createKey}
      texts={
        account.api_key
          ? { button: "Show the key", running: "Loading…", failure: "The key did not load." }
          : { button: "Create a key", running: "Creating…", failure: "No key was created." }
      }
      first="send"
      onClose={onClose}
    >
      {() =>
        account.api_key && (
          <div className="flex flex-wrap gap-x-4">
            <button type="button" onClick={() => setQuestion("replace")} className={QUESTION}>
              Replace the key
            </button>
            <button type="button" onClick={() => setQuestion("revoke")} className={QUESTION}>
              Revoke the key
            </button>
          </div>
        )
      }
    </FormDialog>
  );
}

function HowToUse(): VNode {
  return (
    <Link to="/upload-api" className="text-link hover:text-accent-dark underline">
      How to use it
    </Link>
  );
}

interface KeyAndConfigProps {
  apiKey: ApiKey;
  account: Account;
  onClose: () => void;
}

/** The key, then the config that ShareX opens, which holds it. */
function KeyAndConfig({ apiKey, account, onClose }: KeyAndConfigProps): VNode {
  const { duration } = defaultOptions(account.limits);
  const [options, setOptions] = useState<ShareXOptions>({ duration, removeMetadata: false });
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
    <Dialog title="Your API key" onClose={onClose}>
      <div className="mt-2 grid gap-3">
        <p className="text-pretty">
          Anyone who has this key can send files as you. <HowToUse />
        </p>
        <Secret name="key" value={apiKey.key} main />
        <div className="border-ink border-t-2 border-dotted pt-3">
          <h3 className="font-bold">ShareX</h3>
          <p className="text-pretty">
            ShareX is a screenshot program for Windows. Open this config with it: it holds your key.
            The files of ShareX are public.
          </p>
        </div>
        <Choices account={account} options={options} onChange={setOptions} />
        <a {...(file && { href: file })} download="dxd.sxcu" className={panelButton("other")}>
          Download the config
        </a>
        <button type="button" onClick={onClose} className={panelButton("other")}>
          Close
        </button>
      </div>
    </Dialog>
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
