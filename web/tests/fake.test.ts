import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { exampleConfig } from "@/fake/examples";
import { fakeServer } from "@/fake/send";
import { CaptchaRequiredError } from "@/upload/captcha";
import type { StoredFile, UploadOptions } from "@/upload/types";

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

const options: UploadOptions = {
  visibility: "public",
  password: "",
  duration: 86400,
  removeMetadata: false,
};

it("asks for a captcha before the first upload, then every 3", async () => {
  const { send, solveCaptcha } = fakeServer(exampleConfig("captcha").captcha);
  const upload = (): Promise<StoredFile> =>
    send(new File(["a"], "a.txt"), options, vi.fn(), new AbortController().signal);

  for (let round = 0; round < 2; round += 1) {
    await expect(upload()).rejects.toThrow(CaptchaRequiredError);
    await solveCaptcha("token");
    for (let count = 0; count < 3; count += 1) {
      const stored = upload();
      await vi.advanceTimersByTimeAsync(1000);
      expect((await stored).size).toBe(1);
    }
  }
});
