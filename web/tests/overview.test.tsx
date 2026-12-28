import { screen, within } from "@testing-library/preact";
import { afterEach, describe, expect, it, vi } from "vitest";
import { formatDay, scaleTop } from "@/admin/chart";
import { openAdmin, RIAS } from "./support/admin";
import { ISSEI, row } from "./support/panel";

afterEach(() => vi.unstubAllGlobals());

it.each([
  [0, 2],
  [1, 2],
  [2, 2],
  [3, 4],
  [9, 10],
  [11, 20],
  [312, 400],
  [401, 1000],
  [1000, 2000],
])("draws up to %i on a scale that ends at %i", (highest, top) => {
  expect(scaleTop(highest)).toBe(top);
});

it("names a day of the server in UTC", () => {
  const day = { day: Date.UTC(2026, 11, 28) / 1000, count: 0, size: 0 };
  expect(formatDay(day, "long")).toBe("December 28");
  expect(formatDay(day, "short")).toBe("Dec 28");
});

describe("the overview of the site", () => {
  it("shows what the site holds", async () => {
    const { user, path } = await openAdmin("/admin", {
      accounts: [RIAS, { ...ISSEI, elsewhere: 4_000_000 }, { username: "asia", password: "x" }],
      files: [
        { id: "a", name: "a.png", owner: "issei", category: "image", size: 1_000_000 },
        { id: "b", name: "b.mp4", owner: null, category: "video", size: 3_000_000, password: "p" },
      ],
      storages: [
        { name: "ssd", enabled: true, used: 7e9, disk_free: 2e9, disk_total: 8e9 },
        { name: "usb", enabled: false, used: 1e9, disk_free: null, disk_total: null },
      ],
    });
    const part = async (name: string): Promise<HTMLElement> =>
      await screen.findByRole("region", { name });
    expect(await part("Storage")).toHaveTextContent(
      "8 GB of 8 GB, with 3 MB from people without an account",
    );
    expect(row("ssd").getByText("2 GB free of 8 GB")).toBeVisible();
    expect(row("usb, off").getByText("Its disk does not answer")).toBeVisible();
    expect(await part("Files")).toHaveTextContent("2 files, 1 private and 2 permanent");
    expect(row("Videos").getByText("1 file, 3 MB")).toBeVisible();
    expect(await part("Accounts")).toHaveTextContent(
      "3 accounts, 0 with blocked uploads and 0 banned",
    );
    const top = within(screen.getByRole("list", { name: "Accounts that use the most storage" }));
    expect(top.getAllByRole("listitem").map((item) => item.textContent)).toEqual(["issei5 MB"]);
    expect(screen.getByRole("link", { name: "Overview" })).toHaveAttribute("aria-current", "page");
    await user.click(top.getByRole("link", { name: "issei" }));
    expect(path()).toBe("/admin/accounts/issei");
    await screen.findByRole("heading", { name: "issei" });
    expect(screen.getByRole("link", { name: "Overview" })).not.toHaveAttribute("aria-current");
  });

  it("shows the uploads of each day, in a chart and in a table", async () => {
    const { user } = await openAdmin("/admin", {
      daily: [
        { count: 3, size: 9_000_000 },
        { count: 0, size: 0 },
        { count: 1, size: 1_000_000 },
      ],
    });
    const part = within(await screen.findByRole("region", { name: "Uploads per day" }));
    expect(part.getByText("30 days: 4 files, 10 MB")).toBeVisible();
    await user.click(part.getByText("Numbers of each day"));
    const [, today, yesterday] = part.getAllByRole("row");
    expect(today).toHaveTextContent(/11 MB$/);
    expect(yesterday).toHaveTextContent(/00 bytes$/);
    expect(part.getAllByRole("row")).toHaveLength(31);
  });

  it("works on a site without any file, whose disks do not answer", async () => {
    await openAdmin("/admin", {
      storages: [{ name: "main", enabled: true, used: 0, disk_free: null, disk_total: null }],
    });
    const storage = await screen.findByRole("region", { name: "Storage" });
    expect(storage).toHaveTextContent("0 bytes, with 0 bytes from people without an account");
    expect(screen.getByText("30 days: no file")).toBeVisible();
  });

  it("is not for users", async () => {
    await openAdmin("/admin", { accounts: [ISSEI] });
    expect(
      await screen.findByRole("heading", { name: "Only admins can open this page" }),
    ).toBeVisible();
    expect(screen.queryByRole("link", { name: "Overview" })).not.toBeInTheDocument();
  });
});
