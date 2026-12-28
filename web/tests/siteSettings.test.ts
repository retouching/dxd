import { expect, it } from "vitest";
import { readSettings, type TypedSettings, writeSettings } from "@/admin/settings";
import { MockSite } from "../mock/admin/site";
import { mockConfig } from "../mock/config";

const SETTINGS = {
  ...new MockSite(mockConfig(), {}).settings,
  user_max_duration: 100_000, // the API takes any number of seconds
  user_storage: 5_368_709_120, // the form rounds it
};

function read(change: Partial<TypedSettings>): ReturnType<typeof readSettings> {
  return readSettings({ ...writeSettings(SETTINGS), ...change }, SETTINGS);
}

it("finds no change in settings that nobody touched, even the ones that the form rounds", () => {
  expect(read({})).toEqual({ changes: {}, mistakes: {} });
});

it("finds no change in blocked types that somebody removed and added again", () => {
  const [first = "", ...others] = SETTINGS.blocked_types;
  const blocked_types = { chosen: others, text: first.toUpperCase() };
  expect(read({ blocked_types })).toEqual({ changes: {}, mistakes: {} });
});

it.each<[Partial<TypedSettings>, unknown]>([
  [{ user_storage: { amount: "5.5", unit: "GB" } }, { user_storage: 5_500_000_000 }],
  [{ total_storage: { amount: "0", unit: "MB" } }, { total_storage: 0 }],
  [{ user_max_size: { amount: "", unit: "GB" } }, { user_max_size: null }],
  [{ user_max_duration: "30" }, { user_max_duration: 2_592_000 }],
  [{ anonymous_upload_limit: "1,000" }, { anonymous_upload_limit: 1000 }],
  [{ blocked_types: { chosen: [], text: "" } }, { blocked_types: [] }],
  [
    { blocked_types: { chosen: ["exe"], text: "exe,\n.SH  text/HTML" } },
    { blocked_types: ["exe", "sh", "text/html"] },
  ],
])("reads %j", (change, changes) => {
  expect(read(change)).toEqual({ changes, mistakes: {} });
});

it.each<Partial<TypedSettings>>([
  { user_max_size: { amount: "0", unit: "MB" } },
  { user_storage: { amount: "lots", unit: "GB" } },
  { anonymous_max_duration: "8" },
  { admin_max_duration: "36501" },
  { user_max_duration: "1.5" },
  { anonymous_upload_limit: "0" },
  { blocked_types: { chosen: [], text: "exe;" } },
  { blocked_types: { chosen: [], text: "a".repeat(17) } },
  {
    blocked_types: { chosen: Array.from({ length: 500 }, (_, index) => `e${index}`), text: "exe" },
  },
])("refuses %j", (change) => {
  const { changes, mistakes } = read(change);
  expect(changes).toEqual({});
  expect(Object.keys(mistakes)).toEqual(Object.keys(change));
});
