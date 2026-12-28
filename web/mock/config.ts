import type { SiteConfig } from "@/upload/types";

/** The settings of a new site, with every page. */
export function mockConfig(changes: Partial<SiteConfig> = {}): SiteConfig {
  return {
    captcha: null,
    registration_mode: "invite",
    anonymous_uploads: true,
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
    upload: { part_size: 16_777_216, parallel_parts: 4 },
    pages: ["faq", "privacy", "terms"],
    ...changes,
  };
}
