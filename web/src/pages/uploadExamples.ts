/** A program that sends a file, with a key to replace. */
export interface UploadExample {
  language: string;
  text: string;
}

/** The same upload in several languages. A test runs the ones for curl and JavaScript. */
export function uploadExamples(address: string, duration: number): readonly UploadExample[] {
  return [
    {
      language: "curl",
      text: `curl "${address}?duration=${duration}" -H "Authorization: Bearer YOUR_API_KEY" -F "file=@photo.png"`,
    },
    {
      language: "JavaScript",
      text: `// Run it with Node.js: node upload.mjs
import { readFile } from "node:fs/promises";

const address = "${address}?duration=${duration}";
const form = new FormData();
form.append("file", new Blob([await readFile("photo.png")]), "photo.png");

const response = await fetch(address, {
  method: "POST",
  headers: { Authorization: "Bearer YOUR_API_KEY" },
  body: form,
});
const { data, error } = await response.json();
console.log(error ? error.detail : data.url);`,
    },
    {
      language: "Python",
      text: `# It needs a package: pip install requests
import requests

with open("photo.png", "rb") as photo:
    response = requests.post(
        "${address}",
        params={"duration": ${duration}},
        headers={"Authorization": "Bearer YOUR_API_KEY"},
        files={"file": photo},
    )
answer = response.json()
print(answer["data"]["url"] if response.ok else answer["error"]["detail"])`,
    },
  ];
}
