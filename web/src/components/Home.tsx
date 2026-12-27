import { type ComponentType, type ReactElement, useRef, useState } from "react";
import { flushSync } from "react-dom";
import { CaptchaStep } from "@/components/CaptchaStep";
import { FileButton } from "@/components/FileButton";
import { Medallion } from "@/components/Medallion";
import { Options } from "@/components/Options";
import { PendingFiles } from "@/components/PendingFiles";
import { SiteLinks } from "@/components/SiteLinks";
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
    <div data-mascot={mascot.key}>
      <div aria-hidden="true" className="ground fixed inset-0 -z-10" />
      <main className="ml-[round(down,max(0px,(100%-600px)/2),1px)] flex min-h-svh max-w-[600px] flex-col items-center px-4 pt-[round(down,max(12px,50svh-345px),1px)] pb-6 min-[480px]:pt-[round(down,max(12px,50svh-390px),1px)]">
        <Medallion mascot={mascot} ids={stored.map(({ id }) => id)} turning={held || sending} />
        <h1 translate="no" className="site-title relative -mt-4 min-[480px]:-mt-6">
          dxd.moe
        </h1>
        <p className="pixel-16 text-accent-ink w-even mt-3 font-bold min-[480px]:mt-4">
          Kawaii encrypted file hosting~
        </p>

        <section
          aria-label="Upload"
          className="border-ink bg-paper mt-4 w-full border-2 shadow-[0_12px_0_-2px_var(--color-accent-dark),0_12px_0_var(--color-ink)] min-[480px]:mt-5"
        >
          {config.anonymous_uploads ? (
            <div className="p-4 min-[480px]:p-5">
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
            </div>
          ) : (
            <div className="p-4 min-[480px]:p-5">
              <a
                href="/login"
                className="pixel-16 bevel border-ink bg-accent text-on-accent hover:bg-accent-dark hover:text-paper grid min-h-14 grid-cols-1 place-items-center border-2 px-4 font-bold"
              >
                <span className="w-even">Log in to upload files</span>
              </a>
              <p className="mt-3 text-center">Only people with an account can upload files here.</p>
            </div>
          )}
        </section>

        <div className="mt-8 max-w-full">
          <SiteLinks config={config} />
        </div>
        <p role="status" className="sr-only">
          {resume
            ? "Solve the captcha to start the upload"
            : stored[0] &&
              `${stored.length === 1 ? "1 file is" : `${stored.length} files are`} online`}
        </p>
      </main>
    </div>
  );
}
