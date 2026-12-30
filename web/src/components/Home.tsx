import type { VNode } from "preact";
import { useRef, useState } from "preact/hooks";
import type { Account } from "@/account/types";
import type { SolveCaptcha } from "@/captcha/required";
import { buttonLook } from "@/components/buttonLook";
import { CaptchaStep } from "@/components/CaptchaStep";
import { FileButton } from "@/components/FileButton";
import { Options } from "@/components/Options";
import { Page } from "@/components/Page";
import { PendingFiles } from "@/components/PendingFiles";
import { UploadList } from "@/components/UploadList";
import { useSitePath } from "@/components/useSitePath";
import { flushSync } from "@/library/flushSync";
import type { Mascot } from "@/mascots";
import { formatSize } from "@/upload/format";
import { defaultOptions, needsPassword } from "@/upload/options";
import type { Send, SiteConfig } from "@/upload/types";
import { useIncomingFiles } from "@/upload/useIncomingFiles";
import { useUploads } from "@/upload/useUploads";

interface HomeProps {
  config: SiteConfig;
  account: Account | null;
  /** Closes the session and shows the page without the account. */
  logOut: () => Promise<void>;
  mascot: Mascot;
  send: Send;
  solveCaptcha: SolveCaptcha;
}

export function Home({ config, account, logOut, mascot, send, solveCaptcha }: HomeProps): VNode {
  const pathOf = useSitePath();
  const limits = account?.limits ?? config.limits.anonymous;
  const open = account !== null || config.anonymous_uploads;
  const [optionsOpen, setOptionsOpen] = useState(false);
  const [options, setOptions] = useState(() => defaultOptions(limits));
  const [pending, setPending] = useState<readonly File[]>([]);
  const password = useRef<HTMLInputElement>(null);
  const { uploads, add, remove, resume } = useUploads(send, limits.max_size);

  /** Sends files, or keeps them until they have a password. */
  function receive(files: readonly File[]): void {
    if (files.length === 0) {
      return;
    }
    if (needsPassword(options)) {
      flushSync(() => {
        setOptionsOpen(true);
        setPending(files);
      });
      password.current?.focus();
      return;
    }
    setPending([]);
    add(files, options);
  }

  const receiveMore = (files: readonly File[]): void => receive([...pending, ...files]);
  const uploadPending = (): void => receive(pending);

  const held = useIncomingFiles(open, receiveMore);
  const sending = uploads.some(
    ({ state }) => state.status === "sending" || state.status === "scanning",
  );
  const stored = uploads.flatMap(({ state }) => (state.status === "done" ? [state.stored] : []));

  return (
    <Page
      config={config}
      account={account}
      logOut={logOut}
      mascot={mascot}
      home
      ids={stored.map(({ id }) => id)}
      busy={held || sending}
      label="Upload"
    >
      {open ? (
        <>
          <FileButton held={held} onFiles={receiveMore} />
          <div className="mt-3">
            <Options
              open={optionsOpen}
              onToggle={() => setOptionsOpen(!optionsOpen)}
              limits={limits}
              options={options}
              onChange={setOptions}
              onSubmit={uploadPending}
              refused={pending.length > 0 && needsPassword(options)}
              password={password}
            />
          </div>
          <p className="mt-3">
            Maximum size per file:{" "}
            <b>{limits.max_size === null ? "none" : formatSize(limits.max_size)}</b>
          </p>
          {pending.length > 0 && (
            <PendingFiles
              files={pending}
              onUpload={uploadPending}
              onCancel={() => {
                setPending([]);
                password.current?.focus();
              }}
            />
          )}
          {config.captcha && resume && (
            <CaptchaStep config={config.captcha} solve={solveCaptcha} onSolved={resume}>
              <b>Solve the captcha to start the upload.</b> It is enough for{" "}
              {config.captcha.uploads === 1 ? "1 file" : `${config.captcha.uploads} files`}.
            </CaptchaStep>
          )}
          <UploadList uploads={uploads} onRemove={remove} />
        </>
      ) : (
        <>
          <a
            href={pathOf("/login")}
            className={`${buttonLook("main")} pixel-16 grid min-h-14 grid-cols-1 place-items-center px-4`}
          >
            <span className="w-even">Log in to upload files</span>
          </a>
          <p className="mt-3 text-center">Only people with an account can upload files here.</p>
        </>
      )}
      <p role="status" className="sr-only">
        {resume
          ? "Solve the captcha to start the upload"
          : stored[0] &&
            `${stored.length === 1 ? "1 file is" : `${stored.length} files are`} online`}
      </p>
    </Page>
  );
}
