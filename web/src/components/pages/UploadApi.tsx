import type { VNode } from "preact";
import type { Account } from "@/account/types";
import { FigurePage } from "@/components/FigurePage";
import { Code, Term, Title } from "@/components/pages/blocks";
import { Examples } from "@/components/pages/Examples";
import { LargeFiles } from "@/components/pages/LargeFiles";
import { Sample } from "@/components/pages/Sample";
import { SiteLinks } from "@/components/SiteLinks";
import type { Mascot } from "@/mascots";
import { UPLOAD_ERRORS } from "@/pages/uploadErrors";
import { uploadExamples } from "@/pages/uploadExamples";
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
  /** Closes the session and shows the page without the account. */
  logOut: () => Promise<void>;
  mascot: Mascot;
  /** Where a program sends its files. */
  address: string;
}

/** Explains to everyone how a program sends files with an API key. */
export function UploadApi({ config, account, logOut, mascot, address }: UploadApiProps): VNode {
  const limits = account?.limits ?? config.limits.user;
  const duration = defaultOptions(limits).duration ?? limits.min_duration;
  return (
    <FigurePage
      mascot={mascot}
      title="Upload API"
      size="text"
      footer={<SiteLinks config={config} loggedIn={account !== null} logOut={logOut} />}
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
          in a form. These examples send a file that stays {formatDuration(duration)}:
        </p>
        <Examples name="example" examples={uploadExamples(address, duration)} />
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

        <LargeFiles
          address={address}
          duration={duration}
          permanent={limits.permanent}
          partSize={config.upload.part_size}
          parallelParts={config.upload.parallel_parts}
        />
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
