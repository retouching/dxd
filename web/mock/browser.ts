import type { CaptchaScript } from "@/captcha/provider";
import type { SiteConfig } from "@/upload/types";
import { seconds } from "./answer";
import { MockApi } from "./api";
import { mockConfig } from "./config";
import { exampleSite } from "./exampleSite";
import { exampleAccounts, exampleAlbums, exampleFiles, otherAlbums, otherFiles } from "./examples";
import { mockNetwork } from "./network";
import { APP_CODE } from "./settings";

// "pnpm mock" loads this file before each page. The address chooses what the site shows, such as /?example=uploads.

const ADDRESS = "/api";
const DAY = 86_400;
const NOW = seconds();
const SPEED = 24_000_000; // bytes per second
const TICK = 80;
const SCAN = 2500; // milliseconds before each answer of the antivirus, which gives its verdict in the second one
const STUCK = { name: "school festival 2026.mp4", share: 0.42 };

// A deletion link opens in another tab, whose API has never seen the file. Every code works there, except this one.
// Invites and reset links follow the same rule.
const EXPIRED = "expired";

const REGISTRATION: Readonly<Record<string, SiteConfig["registration_mode"]>> = {
  open: "open",
  closed: "disabled",
};

const code = window.location.hash.slice(1);
const search = new URLSearchParams(window.location.search);
const example = search.get("example");
const delay = Number(search.get("delay")); // in milliseconds, before each answer
const api = new MockApi({
  accounts: [
    {
      username: "issei",
      password: "password",
      storage_limit: 50_000_000_000,
      elsewhere: 38_200_000_000,
      created_at: NOW - 299 * DAY,
      passkeys: [
        { id: "laptop", name: "laptop", created_at: NOW - 40 * DAY, last_used_at: NOW - DAY },
        { id: "phone", name: "phone", created_at: NOW - 3 * DAY },
      ],
    },
    {
      username: "rias",
      password: "password",
      role: "admin",
      code: APP_CODE,
      elsewhere: 812_604_118_221,
      created_at: NOW - 301 * DAY,
    },
    { username: "akeno", password: "password", role: "admin", created_at: NOW - 300 * DAY },
    {
      username: "sirzechs",
      password: "password",
      role: "root",
      code: APP_CODE,
      created_at: NOW - 302 * DAY,
    },
    ...exampleAccounts(),
  ],
  files: [...exampleFiles("issei"), ...otherFiles()].toSorted(
    (a, b) => (b.uploaded_at ?? NOW) - (a.uploaded_at ?? NOW),
  ),
  albums: [...exampleAlbums("issei"), ...otherAlbums()],
  codes: code === EXPIRED ? [] : [code],
  invites: [
    ...(code === EXPIRED || code === "" ? [] : [{ code }]),
    { created_at: NOW - DAY },
    { created_at: NOW - 6 * DAY },
  ],
  blocks: [
    { id: "range", range: "203.0.113.0/24", until: NOW + 14 * DAY },
    { id: "address", range: "2001:db8::1f", until: null },
  ],
  ...exampleSite(),
  resets: code === EXPIRED ? {} : { [code]: "issei" },
  antivirus: example === "antivirus",
  config: mockConfig({
    registration_mode: REGISTRATION[example ?? ""] ?? "invite",
    anonymous_uploads: example !== "closed",
    pages: ["faq", "privacy"],
    captcha:
      example === "captcha" ? { provider: "turnstile", site_key: "example", uploads: 3 } : null,
  }),
});

const left = new Map<string, number>();

/** Bytes that a file can still send. The file of the example never goes past its share. */
function allowance(path: string): { take: (bytes: number) => number } {
  const id = path.split("/")[3] ?? "";
  const upload = api.upload(id);
  const stops = example === "uploads" && upload?.name === STUCK.name;
  return {
    take: (bytes) => {
      const rest =
        left.get(id) ?? (stops ? Math.ceil(upload.size * STUCK.share) : Number.POSITIVE_INFINITY);
      const taken = Math.min(rest, bytes);
      left.set(id, rest - taken);
      return taken;
    },
  };
}

function pause(duration = TICK): Promise<void> {
  return new Promise((resolve) => {
    setTimeout(resolve, duration);
  });
}

const network = mockNetwork(api, {
  address: ADDRESS,
  delay: (path) => pause(example === "antivirus" && path.endsWith("/complete") ? SCAN : delay),
  sendBytes: async function* send({ path, size, signal }) {
    const { take } = allowance(path);
    let sent = 0;
    while (sent < size && !signal.aborted) {
      await pause();
      sent += take(Math.min(size - sent, (SPEED * TICK) / 4000));
      yield sent;
    }
  },
});

/** Stands in for the widget of the provider, at its size. It accepts everyone. */
const captcha: CaptchaScript = {
  render: (container, { size, callback }) => {
    const label = document.createElement("label");
    const [width, height] = size === "compact" ? [150, 140] : [300, 65];
    label.style.cssText = `display: flex; align-items: center; gap: 12px; padding: 0 16px; border: 2px solid; background: white; width: ${width}px; height: ${height}px`;
    const box = document.createElement("input");
    box.type = "checkbox";
    box.style.cssText = "width: 24px; height: 24px";
    box.addEventListener("change", () => {
      box.disabled = true;
      setTimeout(callback, 700, "example");
    });
    label.append(box, "I am human (example)");
    container.replaceChildren(label);
    return "example";
  },
  remove: () => undefined,
};

Object.assign(window, network, { turnstile: captcha });

/** Stands in for a passkey of the first account. */
class ExamplePasskey extends EventTarget {
  toJSON(): unknown {
    return { id: "example" };
  }
}
Object.setPrototypeOf(ExamplePasskey.prototype, PublicKeyCredential.prototype);
async function examplePasskey(): Promise<PublicKeyCredential | null> {
  await pause();
  const passkey: unknown = Reflect.construct(ExamplePasskey, []);
  return passkey instanceof PublicKeyCredential ? passkey : null;
}
navigator.credentials.get = examplePasskey;
navigator.credentials.create = examplePasskey;

/** A file of any size that takes no memory: its parts are the same bytes. */
function largeFile(name: string, size: number): File {
  const part = new Blob([new Uint8Array(1_000_000)]);
  const parts = Array.from({ length: Math.floor(size / part.size) }, () => part);
  return new File([...parts, part.slice(0, size % part.size)], name);
}

/** Chooses files that end in these states: refused, online, sending and waiting. */
function chooseExamples(input: HTMLInputElement): void {
  const dataTransfer = new DataTransfer();
  for (const [name, size] of [
    ["setup.exe", 6_120_448],
    ["club president.png", 1_248_903],
    [STUCK.name, 184_320_771],
    ["ending theme (final mix).flac", 38_412_006],
  ] as const) {
    dataTransfer.items.add(largeFile(name, size));
  }
  input.files = dataTransfer.files;
  input.dispatchEvent(new Event("change", { bubbles: true }));
}

if (example === "uploads") {
  const observer = new MutationObserver(() => {
    const input = document.querySelector<HTMLInputElement>("input[type=file]");
    if (input) {
      observer.disconnect();
      setTimeout(chooseExamples, 100, input); // StrictMode stops the uploads that start before the page is ready
    }
  });
  observer.observe(document, { childList: true, subtree: true });
}
