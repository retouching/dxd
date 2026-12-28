import type { ComponentChildren, VNode } from "preact";
import type { Account } from "@/account/types";
import { FigurePage } from "@/components/FigurePage";
import { Sample } from "@/components/pages/Sample";
import { SiteLinks } from "@/components/SiteLinks";
import type { Mascot } from "@/mascots";
import { UPLOAD_ERRORS } from "@/pages/uploadErrors";
import { Link } from "@/router/Link";
import { formatDuration, formatSize } from "@/upload/format";
import { defaultOptions, PASSWORD_LENGTH } from "@/upload/options";
import type { Limits, SiteConfig } from "@/upload/types";

const LINK = "text-link hover:text-accent-dark underline";

const ANSWER = `{
  "data": {
    "id": "k2m9x4qd7a",
    "url": "https://files.example.com/k2m9x4qd7a.png",
    "name": "photo.png",
    "size": 100000,
    "visibility": "public",
    "expires_at": 1798934400,
    "deletion_url": "https://example.com/delete#…"
  }
}`;

const REFUSAL = `{
  "error": {
    "code": "file_too_large",
    "detail": "The file is too large",
    "data": {"limit": 5000000000}
  }
}`;

interface UploadApiProps {
  config: SiteConfig;
  account: Account | null;
  mascot: Mascot;
  /** Where a program sends its files. */
  address: string;
}

/** Explains to everyone how a program sends files with an API key. */
export function UploadApi({ config, account, mascot, address }: UploadApiProps): VNode {
  const limits = account?.limits ?? config.limits.user;
  const { duration } = defaultOptions(limits);
  return (
    <FigurePage
      mascot={mascot}
      title="Upload API"
      size="text"
      footer={<SiteLinks config={config} loggedIn={account !== null} />}
    >
      <div className="mt-3 grid grid-cols-1 gap-3 text-pretty wrap-anywhere">
        <p>
          A program can send files here with the API key of an account. The key can do nothing else.
        </p>
        <p>
          <AccountLink to="/account/api-key" loggedIn={account !== null}>
            {account ? "Get your API key" : "Log in to get your API key"}
          </AccountLink>
          . ShareX needs nothing from this page, only{" "}
          <AccountLink to="/account/sharex" loggedIn={account !== null}>
            its config
          </AccountLink>
          .
        </p>

        <Title>Send a file</Title>
        <p>
          Send a <Code>POST</Code> request with the key in <Code>Authorization</Code> and the file
          in a form. With curl, for a file that stays{" "}
          {formatDuration(duration ?? limits.min_duration)}:
        </p>
        <Sample
          name="command"
          text={`curl "${address}?duration=${duration ?? limits.min_duration}" -H "Authorization: Bearer YOUR_API_KEY" -F "file=@photo.png"`}
        />
        <p>
          Maximum size per file:{" "}
          <b>{limits.max_size === null ? "none" : formatSize(limits.max_size)}</b>
        </p>

        <Title>Options</Title>
        <p>These two go in the address:</p>
        <dl className="grid gap-2">
          <Term name="duration">{describeDuration(limits)}</Term>
          <Term name="remove_metadata">
            <Code>true</Code> removes the metadata of an image, a video or a sound, such as the
            place and the device. Without it, the file is stored as it is.
          </Term>
        </dl>
        <p>
          These two go in the form, before <Code>file</Code>, which comes last:
        </p>
        <dl className="grid gap-2">
          <Term name="visibility">
            <Code>public</Code>, or <Code>private</Code> for a file with a password. Without it, the
            file is public.
          </Term>
          <Term name="password">
            The password of a private file, with at least {PASSWORD_LENGTH} characters.
          </Term>
        </dl>

        <Title>Answer</Title>
        <p>
          The server answers <Code>201</Code> with the file. These are the main fields:
        </p>
        <Sample text={ANSWER} />
        <p>
          <Code>url</Code> is the link to share. <Code>deletion_url</Code> is a secret link that
          deletes the file, and only this answer has it. <Code>expires_at</Code> is a number of
          seconds since 1970, or <Code>null</Code> for a file without an end date.
        </p>

        <Title>Errors</Title>
        <p>
          An error has a <Code>code</Code> for programs and a <Code>detail</Code> for people:
        </p>
        <Sample text={REFUSAL} />
        <dl className="grid gap-2">
          {UPLOAD_ERRORS.map(({ code, status, text }) => (
            <Term key={code} name={code} note={status}>
              {text}
            </Term>
          ))}
        </dl>

        <Title>Large files</Title>
        <p>
          A proxy can refuse a large request, and a form that stops has to start again. A file in
          parts can resume for 24 hours:
        </p>
        <ol className="grid list-decimal grid-cols-1 gap-3 pl-6">
          <li>
            <div className="grid grid-cols-1 gap-2">
              <p>
                Send this JSON to the same address, with the key and without a form. The options go
                there too. <Code>duration</Code> is required, with <Code>null</Code> for a file
                without an end date.
              </p>
              <Sample name="JSON" text={describeLarge(duration ?? limits.min_duration)} />
              <p>
                The answer has <Code>id</Code>, <Code>upload_token</Code>, <Code>part_size</Code>,{" "}
                <Code>part_count</Code> and <Code>parallel_parts</Code>.
              </p>
            </div>
          </li>
          <li>
            Send the bytes of each part to <Code>{`PUT ${address}/{id}/parts/{number}`}</Code>, with{" "}
            <Code>upload_token</Code> in the place of the key. The first number is 1. Every part has{" "}
            <Code>part_size</Code> bytes, except the last one, which has the rest. Send up to{" "}
            <Code>parallel_parts</Code> of them at the same time.
          </li>
          <li>
            Finish with <Code>{`POST ${address}/{id}/complete`}</Code> and the same token. The
            answer is the file. If it is <Code>202</Code>, the antivirus is still reading the file:
            send the same request again at once.
          </li>
        </ol>
        <p>
          To resume, <Code>{`GET ${address}/{id}`}</Code> gives the numbers of the parts that the
          server has, in <Code>parts</Code>.
        </p>
      </div>
    </FigurePage>
  );
}

interface AccountLinkProps {
  to: "/account/api-key" | "/account/sharex";
  loggedIn: boolean;
  children: string;
}

/** A link to a window of the account, after a login if it takes one. */
function AccountLink({ to, loggedIn, children }: AccountLinkProps): VNode {
  return (
    <Link {...(loggedIn ? { to } : { to: "/login", state: { next: to } })} className={LINK}>
      {children}
    </Link>
  );
}

function describeDuration({ min_duration: min, max_duration: max, permanent }: Limits): string {
  const from = `How long the file stays, in seconds: from ${min} (${formatDuration(min)})`;
  const to = max === null ? "" : ` to ${max} (${formatDuration(max)})`;
  const without = permanent
    ? "Without it, the file has no end date."
    : "It is required on this site.";
  return `${from}${to}. ${without}`;
}

function describeLarge(duration: number): string {
  return `{
  "name": "video.mp4",
  "size": 184300000,
  "visibility": "public",
  "duration": ${duration}
}`;
}

function Title({ children }: { children: string }): VNode {
  return <h2 className="border-ink mt-2 border-t-2 border-dotted pt-3 font-bold">{children}</h2>;
}

function Code({ children }: { children: string }): VNode {
  return (
    <code translate={false} className="pixel-14 bg-tile box-decoration-clone px-1">
      {children}
    </code>
  );
}

interface TermProps {
  name: string;
  /** What comes after the name, such as the status of an error. */
  note?: number;
  children: ComponentChildren;
}

function Term({ name, note, children }: TermProps): VNode {
  return (
    <div>
      <dt translate={false}>
        <b>{name}</b> {note}
      </dt>
      <dd>{children}</dd>
    </div>
  );
}
