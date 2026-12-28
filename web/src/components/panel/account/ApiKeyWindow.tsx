import type { VNode } from "preact";
import { useState } from "preact/hooks";
import type { AccountSettings, ApiKey } from "@/account/settings";
import { ReplaceKey } from "@/components/panel/account/ReplaceKey";
import { Secret } from "@/components/panel/account/Secret";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { Dialog } from "@/components/panel/Dialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { panelButton, QUESTION } from "@/components/panel/look";
import { usePanel } from "@/components/panel/panelContext";
import { Link } from "@/router/Link";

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
  const show = async (ask: () => Promise<ApiKey>): Promise<void> => {
    setKey(await confirmed(ask));
    refresh();
  };

  if (key) {
    return (
      <Dialog title="Your API key" onClose={onClose}>
        <div className="mt-2 grid gap-3">
          <p className="text-pretty">
            Anyone who has this key can send files as you. <HowToUse />
          </p>
          <Secret name="key" value={key.key} main />
          <button type="button" onClick={onClose} className={panelButton("other")}>
            Close
          </button>
        </div>
      </Dialog>
    );
  }
  if (question === "replace") {
    return (
      <ReplaceKey
        replace={() => show(settings.replaceKey)}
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
      send={() => show(account.api_key ? settings.readKey : settings.ensureKey)}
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
