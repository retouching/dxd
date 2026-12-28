import type { VNode } from "preact";
import { Code, Step, Term, Title } from "@/components/pages/blocks";
import { Examples } from "@/components/pages/Examples";
import { Sample } from "@/components/pages/Sample";
import { largeSize, partAnswers, partCommands, partPrograms, partsOf } from "@/pages/partExamples";
import { PART_ERRORS } from "@/pages/uploadErrors";
import { formatSize } from "@/upload/format";

/** A small phone has no room for it. */
const SIZE = "text-right max-[399px]:hidden";

interface LargeFilesProps {
  /** Where a program starts an upload. */
  address: string;
  /** How long the file of the examples stays, in seconds. */
  duration: number;
  /** Whether a file can stay without an end date. */
  permanent: boolean;
  /** In bytes. */
  partSize: number;
  parallelParts: number;
}

/** Explains how a program sends a file in parts, one request at a time. */
export function LargeFiles({
  address,
  duration,
  permanent,
  partSize,
  parallelParts,
}: LargeFilesProps): VNode {
  const size = largeSize(partSize);
  const commands = partCommands(address, { size, partSize, duration });
  const answers = partAnswers(partSize, parallelParts);
  return (
    <>
      <Title>Large files</Title>
      <p>
        A form sends the whole file in one request. If the connection stops, the file starts again
        from its first byte, and some proxies refuse large requests. Above {formatSize(partSize)},
        send the file in parts, so only the missing ones go again.
      </p>
      <p>
        These steps send <Code>video.mp4</Code>, a file of {size} bytes. A program that does all of
        them is at the end.
      </p>

      <Step>1. Start the upload</Step>
      <p>
        Send the name and the exact size of the file in JSON, with the API key, to the same address
        as a form:
      </p>
      <Sample name="command" text={commands.start} />
      <p>
        The options go in this JSON, and none in the address. <Code>visibility</Code> and{" "}
        <Code>duration</Code> are required here
        {permanent && (
          <>
            , with <Code>null</Code> as the duration of a file without an end date
          </>
        )}
        . <Code>remove_metadata</Code> is <Code>true</Code> or <Code>false</Code>, without quotes.
      </p>
      <p>
        The server answers <Code>201</Code> with what the next steps need:
      </p>
      <Sample text={answers.started} />
      <dl className="grid gap-2">
        <Term name="id">
          The upload. It takes the place of <Code>UPLOAD_ID</Code> in the next addresses.
        </Term>
        <Term name="upload_token">
          It takes the place of the API key in the next requests, and works for this upload only.
        </Term>
        <Term name="part_size">The size of a part, in bytes.</Term>
        <Term name="part_count">How many parts the file has.</Term>
        <Term name="parallel_parts">How many parts can go at the same time.</Term>
        <Term name="expires_at">
          When the server deletes the upload if it is not finished, in seconds since 1970.
        </Term>
      </dl>

      <Step>2. Send the parts</Step>
      <p>
        Cut the file every <Code>part_size</Code> bytes. The last part has the rest:
      </p>
      <table className="w-full">
        <thead>
          <tr className="text-left">
            <th>Part</th>
            <th className="text-right">First byte</th>
            <th className="text-right">Last byte</th>
            <th className={SIZE}>Size</th>
          </tr>
        </thead>
        <tbody>
          {partsOf(size, partSize).map(({ number, first, last }) => (
            <tr key={number} className="border-ink border-t-2 border-dotted">
              <td className="py-1">{number}</td>
              <td className="text-right tabular-nums">{first}</td>
              <td className="text-right tabular-nums">{last}</td>
              <td className={`${SIZE} tabular-nums`}>{last - first + 1}</td>
            </tr>
          ))}
        </tbody>
      </table>
      <p>
        Send the bytes of each part as they are, without a form or JSON, to the address that ends
        with its number. On Linux and macOS, <Code>split</Code> cuts the file:
      </p>
      <Sample name="commands" text={commands.send} />
      <p>
        The server answers <Code>200</Code> to each part. They can go in any order. If a part fails,
        send this part again.
      </p>

      <Step>3. Finish the upload</Step>
      <p>When the server has all the parts, ask it for the file:</p>
      <Sample name="command" text={commands.finish} />
      <p>
        It answers <Code>201</Code> with the file, as after a form, and the link works from then on.{" "}
        <Code>202</Code> means that the antivirus is still reading the file: send the same request
        again at once, until the answer is <Code>201</Code> or an error. Two errors are about files
        in parts:
      </p>
      <dl className="grid gap-2">
        {PART_ERRORS.map(({ code, status, text }) => (
          <Term key={code} name={code} note={status}>
            {text}
          </Term>
        ))}
      </dl>

      <Step>If the connection stops</Step>
      <p>
        Until <Code>expires_at</Code>, ask for the parts that the server has:
      </p>
      <Sample name="command" text={commands.resume} />
      <Sample text={answers.resumed} />
      <p>
        Here, part 2 is missing in <Code>parts</Code>: send it, then finish. To cancel the upload,
        send a <Code>DELETE</Code> request to the same address.
      </p>

      <Step>All the steps in one program</Step>
      <p>It sends the parts one after the other, then shows the link of the file:</p>
      <Examples name="program" examples={partPrograms(address, duration)} />
    </>
  );
}
