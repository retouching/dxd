import { type ComponentType, type ReactElement, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { buttonLook } from "@/components/buttonLook";
import { CaptchaStep } from "@/components/CaptchaStep";
import { FileButton } from "@/components/FileButton";
import { Options } from "@/components/Options";
import { Page } from "@/components/Page";
import { PendingFiles } from "@/components/PendingFiles";
import { UploadList } from "@/components/UploadList";
import type { Mascot } from "@/mascots";
import type { CaptchaWidgetProps, SolveCaptcha } from "@/upload/captcha";
import { formatSize } from "@/upload/format";
import { defaultOptions, needsPassword } from "@/upload/options";
import type { Send, SiteConfig, Upload } from "@/upload/types";
import { useIncomingFiles } from "@/upload/useIncomingFiles";
import { useUploads } from "@/upload/useUploads";

interface HomeProps {
  config: SiteConfig;
  mascot: Mascot;
  send: Send;
  /** The widget of the captcha, for a site that has one. */
  Captcha: ComponentType<CaptchaWidgetProps>;
  solveCaptcha: SolveCaptcha;
  /** Uploads that the list already has. */
  initial?: readonly Upload[];
}

export function Home({
  config,
  mascot,
  send,
  Captcha,
  solveCaptcha,
  initial = [],
}: HomeProps): ReactElement {
  const limits = config.limits.anonymous;
  const [optionsOpen, setOptionsOpen] = useState(false);
  const [options, setOptions] = useState(() => defaultOptions(limits));
  const [pending, setPending] = useState<readonly File[]>([]);
  const password = useRef<HTMLInputElement>(null);
  const { uploads, add, remove, resume } = useUploads(send, limits.max_size, initial);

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

  const held = useIncomingFiles(config.anonymous_uploads, receiveMore);
  const sending = uploads.some(({ state }) => state.status === "sending");
  const stored = uploads.flatMap(({ state }) => (state.status === "done" ? [state.stored] : []));

  return (
    <Page
      config={config}
      mascot={mascot}
      ids={stored.map(({ id }) => id)}
      busy={held || sending}
      label="Upload"
    >
      {config.anonymous_uploads ? (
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
            <CaptchaStep
              Widget={Captcha}
              uploads={config.captcha.uploads}
              solve={solveCaptcha}
              onSolved={resume}
            />
          )}
          <UploadList uploads={uploads} onRemove={remove} />
        </>
      ) : (
        <>
          <a
            href="/login"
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
