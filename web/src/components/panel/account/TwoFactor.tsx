import type { ComponentChildren, VNode } from "preact";
import { useState } from "preact/hooks";
import type { AccountSettings, TwoFactorSetup } from "@/account/settings";
import { Field } from "@/components/form/Field";
import { QrCode } from "@/components/panel/account/QrCode";
import { Secret } from "@/components/panel/account/Secret";
import { ConfirmDialog } from "@/components/panel/ConfirmDialog";
import { Dialog } from "@/components/panel/Dialog";
import { FormDialog } from "@/components/panel/FormDialog";
import { panelButton } from "@/components/panel/look";
import { usePanel } from "@/components/panel/panelContext";

type Step =
  | { name: "start" | "manage" | "renew" | "turn off" }
  | { name: "code"; setup: TwoFactorSetup }
  /** The server shows these codes once. */
  | { name: "codes"; codes: readonly string[] };

interface TwoFactorProps {
  settings: AccountSettings;
  onDone: (message: string) => void;
  onClose: () => void;
}

/** Sets up the codes of an app, or changes them. */
export function TwoFactor({ settings, onDone, onClose }: TwoFactorProps): VNode {
  const { account, confirmed, refresh } = usePanel();
  const [step, setStep] = useState<Step>({ name: account.two_factor ? "manage" : "start" });

  switch (step.name) {
    case "start":
      return (
        <FormDialog
          title="Set up two-factor login"
          text={
            <p>
              An authenticator app on your phone makes a new code every 30 seconds. A login then
              asks for this code after your password.
            </p>
          }
          values={{}}
          send={async () => {
            const setup = await confirmed(settings.setUpTwoFactor);
            setStep({ name: "code", setup });
          }}
          texts={{ button: "Start", running: "Starting…", failure: "It did not work. Try again." }}
          onClose={onClose}
        />
      );
    case "code":
      return (
        <ConfirmSetup
          setup={step.setup}
          confirm={async (code) => {
            const codes = await confirmed(() => settings.confirmTwoFactor(code));
            refresh();
            setStep({ name: "codes", codes });
          }}
          onClose={onClose}
        />
      );
    case "codes":
      return <RecoveryCodes codes={step.codes} onClose={onClose} />;
    case "manage":
      return (
        <Dialog title="Two-factor login" onClose={onClose}>
          <div className="mt-3 grid gap-2">
            <Choice onClick={() => setStep({ name: "renew" })}>New recovery codes</Choice>
            {account.role === "user" && (
              <Choice onClick={() => setStep({ name: "turn off" })}>Turn it off</Choice>
            )}
            <Choice onClick={onClose}>Cancel</Choice>
          </div>
        </Dialog>
      );
    case "renew":
      return (
        <ConfirmDialog
          title="Make new recovery codes?"
          text="The codes that you saved before stop working."
          button="Make them"
          running="Making…"
          action={async () => {
            const codes = await confirmed(settings.renewRecoveryCodes);
            setStep({ name: "codes", codes });
          }}
          onClose={onClose}
        />
      );
    case "turn off":
      return (
        <ConfirmDialog
          title="Turn off two-factor login?"
          text="Your password is then enough to log in. The recovery codes stop working."
          button="Turn it off"
          running="Turning it off…"
          action={async () => {
            await confirmed(settings.turnOffTwoFactor);
            refresh();
            onDone("Two-factor login is off.");
          }}
          onClose={onClose}
        />
      );
  }
}

function Choice({
  onClick,
  children,
}: {
  onClick: () => void;
  children: ComponentChildren;
}): VNode {
  return (
    <button type="button" onClick={onClick} className={panelButton("other")}>
      {children}
    </button>
  );
}

interface ConfirmSetupProps {
  setup: TwoFactorSetup;
  confirm: (code: string) => Promise<void>;
  onClose: () => void;
}

function ConfirmSetup({ setup, confirm, onClose }: ConfirmSetupProps): VNode {
  const [code, setCode] = useState("");
  return (
    <FormDialog
      title="Add the site to your app"
      text={
        <>
          <p>Scan this code with the app, then enter the 6 digits that it shows.</p>
          <QrCode text={setup.url} label="QR code for the app" />
          <p>
            On this device, you can{" "}
            <a href={setup.url} className="text-link hover:text-accent-dark underline">
              open the app
            </a>
            , or type this key in it:
          </p>
          <Secret name="key" value={setup.secret} />
        </>
      }
      values={{ code }}
      check={(values) =>
        /^\d{6}$/.test(values.code.replaceAll(" ", "")) ? {} : { code: "Enter the 6 digits." }
      }
      send={(values) => confirm(values.code)}
      texts={{ button: "Turn it on", running: "Checking…", failure: "It did not work. Try again." }}
      onClose={onClose}
    >
      {(refusals) => (
        <Field
          label="Code"
          name="code"
          autoComplete="one-time-code"
          inputMode="numeric"
          hint="6 digits"
          value={code}
          onChange={setCode}
          refusal={refusals.code}
        />
      )}
    </FormDialog>
  );
}

function RecoveryCodes({
  codes,
  onClose,
}: {
  codes: readonly string[];
  onClose: () => void;
}): VNode {
  return (
    <Dialog title="Save your recovery codes" onClose={onClose}>
      <p className="mt-2 text-pretty">
        Each one replaces a code of the app once, if you lose your phone. The site does not show
        them again.
      </p>
      <div className="mt-3 grid gap-3">
        <Secret name="codes" value={codes.join("\n")} />
        <button type="button" onClick={onClose} className={panelButton("main")}>
          I saved them
        </button>
      </div>
    </Dialog>
  );
}
