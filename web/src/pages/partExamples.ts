import type { UploadExample } from "@/pages/uploadExamples";

// How a program sends a large file: the request of each step, what the server answers, then all the steps in one program.

const TOKEN = '-H "Authorization: Bearer UPLOAD_TOKEN"';

/** The size of a file that takes three parts. */
export function largeSize(partSize: number): number {
  return Math.round((2.4 * partSize) / 1_000_000) * 1_000_000;
}

/** A part of a file: its number, then its first and its last byte. */
export interface Part {
  number: number;
  first: number;
  last: number;
}

export function partsOf(size: number, partSize: number): readonly Part[] {
  return Array.from({ length: Math.ceil(size / partSize) }, (_, index) => ({
    number: index + 1,
    first: index * partSize,
    last: Math.min((index + 1) * partSize, size) - 1,
  }));
}

/** The commands of each step. "split" names its files part-aa, part-ab and part-ac. */
export function partCommands(
  address: string,
  { size, partSize, duration }: { size: number; partSize: number; duration: number },
): Readonly<Record<"start" | "send" | "finish" | "resume", string>> {
  const upload = `"${address}/UPLOAD_ID`;
  const parts = partsOf(size, partSize).map(
    ({ number }) => `curl -T part-a${"abc".charAt(number - 1)} ${upload}/parts/${number}" ${TOKEN}`,
  );
  return {
    start: `curl "${address}" -H "Authorization: Bearer YOUR_API_KEY" -H "Content-Type: application/json" -d '{
  "name": "video.mp4",
  "size": ${size},
  "visibility": "public",
  "duration": ${duration}
}'`,
    send: [`split -b ${partSize} video.mp4 part-`, ...parts].join("\n"),
    finish: `curl -X POST ${upload}/complete" ${TOKEN}`,
    resume: `curl ${upload}" ${TOKEN}`,
  };
}

/** What the server answers to the start of the upload, then to a program that wants to resume it. */
export function partAnswers(
  partSize: number,
  parallelParts: number,
): Readonly<Record<"started" | "resumed", string>> {
  return {
    started: `{
  "data": {
    "id": "k2m9x4qd7a",
    "upload_token": "eyJhbGciOi…",
    "part_size": ${partSize},
    "part_count": 3,
    "parallel_parts": ${parallelParts},
    "expires_at": 1798416000
  }
}`,
    resumed: `{
  "data": {
    "id": "k2m9x4qd7a",
    "part_size": ${partSize},
    "part_count": 3,
    "parts": [1, 3],
    "expires_at": 1798416000
  }
}`,
  };
}

/** All the steps in one program. A test runs the one in JavaScript. */
export function partPrograms(address: string, duration: number): readonly UploadExample[] {
  return [
    {
      language: "JavaScript",
      text: `// Run it with Node.js: node upload.mjs
import { openAsBlob } from "node:fs";

const address = "${address}";
const file = await openAsBlob("video.mp4");

async function send(method, url, token, body, type) {
  const headers = { Authorization: \`Bearer \${token}\` };
  if (type) headers["Content-Type"] = type;
  const response = await fetch(url, { method, headers, body });
  const { data, error } = await response.json();
  if (error) throw new Error(error.detail);
  return data;
}

// 1. Start the upload
const start = JSON.stringify({
  name: "video.mp4",
  size: file.size,
  visibility: "public",
  duration: ${duration},
});
const upload = await send("POST", address, "YOUR_API_KEY", start, "application/json");
const url = \`\${address}/\${upload.id}\`;
const token = upload.upload_token;

// 2. Send the parts
for (let number = 1; number <= upload.part_count; number++) {
  const end = number * upload.part_size;
  const part = file.slice(end - upload.part_size, end);
  await send("PUT", \`\${url}/parts/\${number}\`, token, part);
}

// 3. Finish, and ask again while the antivirus reads the file
let result;
do {
  result = await send("POST", \`\${url}/complete\`, token);
} while (result.scanning);
console.log(result.url);`,
    },
    {
      language: "Python",
      text: `# It needs a package: pip install requests
import os
import requests

address = "${address}"

def send(method, url, token, **body):
    headers = {"Authorization": f"Bearer {token}"}
    response = requests.request(method, url, headers=headers, **body)
    answer = response.json()
    if not response.ok:
        raise SystemExit(answer["error"]["detail"])
    return answer["data"]

# 1. Start the upload
upload = send("POST", address, "YOUR_API_KEY", json={
    "name": "video.mp4",
    "size": os.path.getsize("video.mp4"),
    "visibility": "public",
    "duration": ${duration},
})
url = f"{address}/{upload['id']}"
token = upload["upload_token"]

# 2. Send the parts
with open("video.mp4", "rb") as video:
    for number in range(1, upload["part_count"] + 1):
        part = video.read(upload["part_size"])
        send("PUT", f"{url}/parts/{number}", token, data=part)

# 3. Finish, and ask again while the antivirus reads the file
result = send("POST", f"{url}/complete", token)
while "scanning" in result:
    result = send("POST", f"{url}/complete", token)
print(result["url"])`,
    },
  ];
}
