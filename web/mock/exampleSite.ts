import type { FileTotal } from "@/admin/site";
import type { MockSiteOptions } from "./admin/site";

const FAQ = `# Which files can I upload?
Every type of file, except the programs that the admins refuse. The home page says how large a file can be.

# How long does a file stay online?
Files without an account stay 7 days at most. With an account, a file can be permanent.

# How do I delete a file?
- With an account: open Files, then choose Delete in the menu of the file.
- Without an account: use the deletion link that the site gave after the upload.

# Who do I ask?
Write to help@example.com.`;

const PRIVACY = `# What the site keeps
- Your username, and a hash of your password.
- The names and the sizes of your files. Their content is encrypted.
- For uploads without an account, the address that sent the file, until the file is deleted.

# What the site never does
It has no ads and no trackers.`;

/** The uploads of the last 30 days, with one day off and one busy day. */
function daily(): readonly FileTotal[] {
  const counts = [
    112, 98, 134, 141, 87, 76, 120, 133, 158, 149, 162, 90, 71, 128, 0, 143, 171, 166, 102, 95, 154,
    187, 312, 204, 121, 109, 163, 178, 192, 64,
  ];
  return counts.map((count, day) => ({
    count,
    size: count * (31_000_000 + (day % 7) * 6_400_000),
  }));
}

/** The settings, the storages and the numbers of the site of "pnpm mock". */
export function exampleSite(): MockSiteOptions {
  return {
    pages: { faq: FAQ, privacy: PRIVACY },
    storages: [
      {
        name: "ssd",
        enabled: true,
        used: 412_300_000_000,
        disk_free: 552_100_000_000,
        disk_total: 1_000_000_000_000,
      },
      {
        name: "hdd",
        enabled: true,
        used: 828_900_000_000,
        disk_free: 2_140_000_000_000,
        disk_total: 3_000_000_000_000,
      },
      { name: "usb", enabled: false, used: 21_400_000_000, disk_free: null, disk_total: null },
    ],
    settings: { user_storage: 50_000_000_000, anonymous_storage: 100_000_000_000 },
    unlisted: {
      image: { count: 11_204, size: 96_400_000_000 },
      video: { count: 2_318, size: 884_200_000_000 },
      audio: { count: 1_906, size: 61_800_000_000 },
      document: { count: 1_472, size: 9_700_000_000 },
      other: { count: 1_435, size: 206_300_000_000 },
    },
    daily: daily(),
  };
}
