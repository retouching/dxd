import rias from "@/assets/images/mascots/rias.png";
import type { SiteConfig, Upload } from "@/upload/types";

// Shows the page in states that need files or other settings, such as /?example=uploads.

const EXAMPLES = ["uploads", "closed", "captcha"] as const;
export type Example = (typeof EXAMPLES)[number];

export function isExample(value: unknown): value is Example {
  return EXAMPLES.some((example) => example === value);
}

export function exampleConfig(example?: Example): SiteConfig {
  return {
    captcha:
      example === "captcha" ? { provider: "turnstile", site_key: "example", uploads: 3 } : null,
    registration_mode: "invite",
    anonymous_uploads: example !== "closed",
    limits: {
      anonymous: {
        max_size: 250_000_000,
        min_duration: 86400,
        max_duration: 604800,
        permanent: false,
      },
      user: {
        max_size: 5_000_000_000,
        min_duration: 86400,
        max_duration: 31536000,
        permanent: true,
      },
    },
    pages: ["faq", "privacy", "terms"],
  };
}

export function exampleUploads(example?: Example): Upload[] {
  if (example !== "uploads") {
    return [];
  }
  return [
    {
      key: "1",
      name: "ending theme (final mix).flac",
      size: 38_412_006,
      state: { status: "waiting" },
    },
    {
      key: "2",
      name: "school festival 2026.mp4",
      size: 184_320_771,
      state: { status: "sending", sent: 77_414_724 },
    },
    {
      key: "3",
      name: "club president.png",
      size: 1_248_903,
      preview: rias,
      state: {
        status: "done",
        stored: {
          id: "k2m9x4qd7a",
          url: "https://files.example.com/k2m9x4qd7a.png",
          size: 1_248_903,
          visibility: "public",
          expires_at: 1_798_934_400,
          deletion_url: "https://example.com/delete#q7v1c8zt3hn5w0rp2ykd",
        },
      },
    },
    {
      key: "4",
      name: "setup.exe",
      size: 6_120_448,
      state: { status: "failed", reason: "This site does not accept files of this type." },
    },
  ];
}
