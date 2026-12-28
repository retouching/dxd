import { afterEach, describe, expect, it, vi } from "vitest";
import { CaptchaRequiredError } from "@/captcha/required";
import { InvalidLinkError } from "@/upload/deletion";
import type { UploadOptions } from "@/upload/types";
import { type MockAnswer, ok, refuse } from "../mock/answer";
import { mockConfig } from "../mock/config";
import { ADDRESS, connect } from "./support/site";

const OPTIONS: UploadOptions = {
  visibility: "public",
  password: "",
  duration: 86400,
  removeMetadata: false,
};
const CAPTCHA = mockConfig({
  captcha: { provider: "turnstile", site_key: "site key", uploads: 2 },
});

function file(name: string, size: number): File {
  return new File([new Uint8Array(size)], name);
}

function never(): AbortSignal {
  return new AbortController().signal;
}

function lines(requests: readonly { method: string; path: string }[]): string[] {
  return requests.map(({ method, path }) => `${method} ${path}`);
}

afterEach(() => vi.useRealTimers());

describe("send", () => {
  it("opens a session, sends the parts, then ends the upload", async () => {
    const { api, mock } = connect({ partSize: 10, parallelParts: 1 });
    const progress = vi.fn<(sent: number) => void>();
    const stored = await api.send(file("photo.png", 25), OPTIONS, progress, never());

    expect(stored).toMatchObject({
      size: 25,
      visibility: "public",
      url: `https://files.example.com/${stored.id}.png`,
    });
    expect(lines(mock.requests)).toEqual([
      "POST /v1/auth/anonymous",
      "POST /v1/uploads",
      "PUT /v1/uploads/upload-2/parts/1",
      "PUT /v1/uploads/upload-2/parts/2",
      "PUT /v1/uploads/upload-2/parts/3",
      "POST /v1/uploads/upload-2/complete",
    ]);
    expect(mock.requests[1]?.body).toEqual({
      name: "photo.png",
      size: 25,
      visibility: "public",
      duration: 86400,
      remove_metadata: false,
    });
    const sent = progress.mock.calls.map(([bytes]) => bytes);
    expect(sent).toEqual(sent.toSorted((a, b) => a - b));
    expect(sent.at(-1)).toBe(25);
  });

  it("sends the password of a private file, and an empty file", async () => {
    const { api, mock } = connect();
    const options = { ...OPTIONS, visibility: "private", password: "long enough" } as const;
    const stored = await api.send(file("empty.txt", 0), options, vi.fn(), never());
    expect(stored.url).toBe(`https://private.example.com/${stored.id}`);
    expect(mock.requests[1]?.body).toMatchObject({ password: "long enough" });
  });

  it("keeps its session, and opens another one when it ends", async () => {
    const { api, mock } = connect();
    await api.send(file("one.txt", 1), OPTIONS, vi.fn(), never());
    await api.send(file("two.txt", 1), OPTIONS, vi.fn(), never());
    const opened = (): number =>
      lines(mock.requests).filter((line) => line === "POST /v1/auth/anonymous").length;
    expect(opened()).toBe(1);
    mock.expireSessions();
    await api.send(file("three.txt", 1), OPTIONS, vi.fn(), never());
    expect(opened()).toBe(2);
  });

  it("opens one session when several requests find out that theirs ended", async () => {
    const { api, mock } = connect();
    await api.send(file("one.txt", 1), OPTIONS, vi.fn(), never());
    mock.expireSessions();
    await Promise.all(
      ["two.txt", "three.txt"].map((name) => api.send(file(name, 1), OPTIONS, vi.fn(), never())),
    );
    const sessions = lines(mock.requests).filter((line) => line === "POST /v1/auth/anonymous");
    expect(sessions).toHaveLength(2);
  });

  it.each<[string, MockAnswer | "no answer"]>([
    ["the connection fails", "no answer"],
    ["the server has a problem", refuse(503, "service_unavailable", "The storage does not answer")],
  ])("sends a part again when %s", async (_, answer) => {
    vi.useFakeTimers();
    const { api, mock } = connect({ partSize: 10 });
    mock.failNext(/parts\/2$/, answer);
    mock.failNext(/parts\/2$/, answer);
    const upload = api.send(file("video.mp4", 25), OPTIONS, vi.fn(), never());
    await vi.advanceTimersByTimeAsync(3000);
    expect((await upload).size).toBe(25);
    expect(lines(mock.requests).filter((line) => line.endsWith("parts/2"))).toHaveLength(3);
  });

  it("stops after a minute without an answer", async () => {
    vi.useFakeTimers();
    const { api, mock } = connect();
    for (let count = 0; count < 7; count++) {
      mock.failNext(/parts\/1$/);
    }
    const upload = expect(api.send(file("a.txt", 1), OPTIONS, vi.fn(), never())).rejects.toThrow(
      "The server does not answer. Try again in a moment.",
    );
    await vi.advanceTimersByTimeAsync(60_000);
    await upload;
  });

  it("sends the parts that the server did not get", async () => {
    const { api, mock } = connect({ partSize: 10 });
    mock.failNext(/complete$/, refuse(409, "upload_incomplete", "Missing", { missing: [2] }));
    await api.send(file("video.mp4", 25), OPTIONS, vi.fn(), never());
    expect(lines(mock.requests).slice(-3)).toEqual([
      "POST /v1/uploads/upload-2/complete",
      "PUT /v1/uploads/upload-2/parts/2",
      "POST /v1/uploads/upload-2/complete",
    ]);
  });

  it("ends the upload again until the antivirus has read the file", async () => {
    vi.useFakeTimers();
    const { api, mock } = connect();
    const scanning = ok({ scanning: true }, 202);
    for (const answer of [scanning, refuse(503, "service_unavailable", "Restart"), scanning]) {
      mock.failNext(/complete$/, answer);
    }
    const onScan = vi.fn<() => void>();
    const upload = api.send(file("setup.zip", 1), OPTIONS, vi.fn(), never(), onScan);
    await vi.advanceTimersByTimeAsync(3000);
    expect((await upload).size).toBe(1);
    expect(onScan).toHaveBeenCalledTimes(2);
    expect(lines(mock.requests).filter((line) => line.endsWith("/complete"))).toHaveLength(4);
  });

  it("says that the antivirus refused a file", async () => {
    const { api } = connect({ antivirus: true });
    await expect(api.send(file("virus.zip", 1), OPTIONS, vi.fn(), never())).rejects.toThrow(
      "The antivirus of this site refused this file.",
    );
    expect((await api.send(file("a.zip", 1), OPTIONS, vi.fn(), never())).size).toBe(1);
  });

  it("cancels the upload on the server when a part is refused", async () => {
    const { api, mock } = connect({ partSize: 10, parallelParts: 1 });
    mock.failNext(/parts\/2$/, refuse(401, "upload_refused", "This upload expired, start again"));
    await expect(api.send(file("video.mp4", 25), OPTIONS, vi.fn(), never())).rejects.toThrow(
      "The upload stopped. Add the file again.",
    );
    expect(lines(mock.requests).slice(-2)).toEqual([
      "PUT /v1/uploads/upload-2/parts/2",
      "DELETE /v1/uploads/upload-2",
    ]);
  });

  it("cancels the upload on the server when somebody stops it", async () => {
    const { api, mock } = connect({ partSize: 10, parallelParts: 1 });
    const controller = new AbortController();
    const progress = (sent: number): void => {
      if (sent > 10) {
        controller.abort();
      }
    };
    await expect(
      api.send(file("video.mp4", 25), OPTIONS, progress, controller.signal),
    ).rejects.toThrow(expect.objectContaining({ name: "AbortError" }));
    await vi.waitFor(() => expect(lines(mock.requests).at(-1)).toBe("DELETE /v1/uploads/upload-2"));
    expect(lines(mock.requests)).not.toContain("PUT /v1/uploads/upload-2/parts/2");
  });

  it("asks for a captcha before the first upload, then after the number of the site", async () => {
    const { api } = connect({ config: CAPTCHA });
    const send = (): Promise<unknown> => api.send(file("a.txt", 1), OPTIONS, vi.fn(), never());
    await expect(send()).rejects.toThrow(CaptchaRequiredError);
    await expect(api.solveCaptcha("wrong")).rejects.toThrow("The captcha was refused.");
    await api.solveCaptcha("right");
    await send();
    await send();
    await expect(send()).rejects.toThrow(CaptchaRequiredError);
  });

  it.each<[MockAnswer, string]>([
    [
      refuse(413, "file_too_large", "The file is too large", { limit: 5_000_000 }),
      "This file is larger than 5 MB, the maximum here.",
    ],
    [refuse(507, "storage_full", "No room"), "This site has no room left for this file."],
    [
      refuse(403, "upload_blocked", "Uploads are blocked", { until: null }),
      "You cannot upload files here.",
    ],
    [
      refuse(403, "upload_blocked", "Uploads are blocked", { until: 1_798_934_400 }),
      "You cannot upload files here until January 3, 2027.",
    ],
    [
      { ...refuse(429, "rate_limited", "Too many requests"), headers: { "Retry-After": "61" } },
      "Too many requests. Try again in 2 minutes.",
    ],
    [refuse(429, "rate_limited", "Too many requests"), "Too many requests. Try again later."],
    [refuse(422, "a_new_code", "Not like this"), "Not like this."],
    [{ status: 200, body: { data: { id: 1 } } }, "This page does not understand the server."],
  ])("explains %o", async (answer, message) => {
    const { api, mock } = connect();
    mock.failNext(/^POST \/v1\/uploads$/, answer);
    await expect(api.send(file("a.txt", 1), OPTIONS, vi.fn(), never())).rejects.toThrow(message);
  });

  it("does not take the page of a proxy for an answer", async () => {
    const { api } = connect();
    vi.stubGlobal("fetch", () =>
      Promise.resolve(new Response("<h1>Bad gateway</h1>", { status: 502 })),
    );
    await expect(api.config()).rejects.toThrow("The server does not answer.");
  });
});

describe("config", () => {
  it("reads the settings once", async () => {
    const { api, mock } = connect({ config: CAPTCHA });
    expect(await api.config()).toEqual(CAPTCHA);
    await api.config();
    expect(lines(mock.requests)).toEqual(["GET /v1/config"]);
  });

  it("asks again after a failure", async () => {
    const { api, mock } = connect();
    mock.failNext(/config/);
    await expect(api.config()).rejects.toThrow("The server does not answer.");
    expect(await api.config()).toEqual(mockConfig());
  });

  it("refuses settings that it does not know", async () => {
    const { api, mock } = connect();
    const body = { data: { ...mockConfig(), registration_mode: "sometimes" } };
    mock.failNext(/config/, { status: 200, body });
    await expect(api.config()).rejects.toThrow("This page does not understand the server.");
  });
});

describe("deleteByLink", () => {
  it("deletes once", async () => {
    const { api } = connect();
    const { deletion_url: link } = await api.send(file("a.txt", 1), OPTIONS, vi.fn(), never());
    const code = new URL(link ?? ADDRESS).hash.slice(1);
    await api.deleteByLink(code);
    await expect(api.deleteByLink(code)).rejects.toThrow(InvalidLinkError);
  });
});
