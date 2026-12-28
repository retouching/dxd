import type { VNode } from "preact";
import { useId, useLayoutEffect, useState } from "preact/hooks";
import type { AccountSettings, ApiKey } from "@/account/settings";
import { type ShareXOptions, shareXConfig } from "@/account/sharex";
import type { Account } from "@/account/types";
import { DurationSelect } from "@/components/DurationSelect";
import { Check } from "@/components/form/Check";
import { ReplaceKey } from "@/components/panel/account/ReplaceKey";
import { Dialog } from "@/components/panel/Dialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { panelButton, QUESTION } from "@/components/panel/look";
import { usePanel } from "@/components/panel/panelContext";
import { defaultOptions } from "@/upload/options";

interface ShareXWindowProps {
  settings: AccountSettings;
  onClose: () => void;
}

/** Gives the config that ShareX opens. It holds the API key of the account, which the first config creates. */
export function ShareXWindow({ settings, onClose }: ShareXWindowProps): VNode {
  const { account, confirmed, refresh } = usePanel();
  const { duration } = defaultOptions(account.limits);
  const [options, setOptions] = useState<ShareXOptions>({ duration, removeMetadata: false });
  const [key, setKey] = useState<ApiKey>();
  const [replacing, setReplacing] = useState(false);
  const make = async (ask: () => Promise<ApiKey>): Promise<void> => {
    setKey(await confirmed(ask));
    refresh();
  };

  if (key) {
    return <Config apiKey={key} options={options} onClose={onClose} />;
  }
  if (replacing) {
    return (
      <ReplaceKey replace={() => make(settings.replaceKey)} onClose={() => setReplacing(false)} />
    );
  }
  return (
    <FormDialog
      title="ShareX"
      text={
        <p>
          ShareX is a screenshot program for Windows. It sends files here with a config that holds
          your API key. These files are public.
          {!account.api_key && " You have no key yet, so the site creates one with the config."}
        </p>
      }
      values={{}}
      send={() => make(settings.ensureKey)}
      texts={{
        button: "Get the config",
        running: "Loading…",
        failure: "The config did not load.",
      }}
      onClose={onClose}
    >
      {() => (
        <>
          <Choices account={account} options={options} onChange={setOptions} />
          {account.api_key && (
            <button
              type="button"
              onClick={() => setReplacing(true)}
              className={`${QUESTION} justify-self-start`}
            >
              Replace the key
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

function Config({ apiKey, options, onClose }: ConfigProps): VNode | null {
  const [file, setFile] = useState<string>();
  useLayoutEffect(() => {
    const url = URL.createObjectURL(
      new Blob([shareXConfig(apiKey, options)], { type: "application/json" }),
    );
    setFile(url);
    return () => URL.revokeObjectURL(url);
  }, [apiKey, options]);
  if (file === undefined) {
    return null; // a browser gives no focus to a link without an address
  }
  return (
    <Dialog title="Your config is ready" onClose={onClose}>
      <div className="mt-2 grid gap-3">
        <p className="text-pretty">
          Download the config and open it with ShareX. Anyone who has it can send files as you.
        </p>
        <a href={file} download="dxd.sxcu" data-first className={panelButton("main")}>
          Download the config
        </a>
        <button type="button" onClick={onClose} className={panelButton("other")}>
          Close
        </button>
      </div>
    </Dialog>
  );
}
