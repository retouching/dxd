import { act, fireEvent, screen, waitFor, within } from "@testing-library/preact";
import type { UserEvent } from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { CaptchaRequiredError, type SolveCaptcha } from "@/captcha/required";
import { Home } from "@/components/Home";
import { chooseMascot } from "@/mascots";
import type { Send, SiteConfig, UploadOptions } from "@/upload/types";
import { mockConfig } from "../mock/config";
import { fakeCaptcha } from "./support/captcha";
import { showPage } from "./support/site";

interface SentFile {
  name: string;
  options: UploadOptions;
  signal: AbortSignal;
  progress: (sent: number) => void;
  scan: () => void;
  store: () => void;
  refuse: (message: string) => void;
  askCaptcha: () => void;
}

interface Server {
  requests: SentFile[];
  send: Send;
}

/** A server that answers when the test says so. */
function server(): Server {
  const requests: SentFile[] = [];
  const send: Send = (sent, options, progress, signal, onScan) =>
    new Promise((resolve, reject) => {
      signal.addEventListener("abort", () => reject(signal.reason));
      requests.push({
        name: sent.name,
        options,
        signal,
        progress: (bytes) => act(() => progress(bytes)),
        scan: () => act(() => onScan?.()),
        store: () =>
          resolve({
            id: "k2m9x4qd7a",
            url: "https://files.example.com/k2m9x4qd7a.png",
            size: sent.size,
            visibility: options.visibility,
            expires_at: Date.UTC(2027, 0, 3, 12) / 1000,
            deletion_url: "https://example.com/delete#q7v1c8zt3hn5w0rp2ykd",
          }),
        refuse: (message) => reject(new Error(message)),
        askCaptcha: () => reject(new CaptchaRequiredError()),
      });
    });
  return { requests, send };
}

async function show(
  send: Send,
  config: SiteConfig = mockConfig(),
  solveCaptcha: SolveCaptcha = () => Promise.resolve(),
): Promise<UserEvent> {
  return await showPage(
    <Home
      config={config}
      account={null}
      logOut={() => Promise.resolve()}
      mascot={chooseMascot("rias")}
      send={send}
      solveCaptcha={solveCaptcha}
    />,
  );
}

function file(name: string, size = 4): File {
  return new File([new Uint8Array(size)], name);
}

function choose(user: UserEvent, ...files: File[]): Promise<void> {
  return user.upload(screen.getByLabelText("Files to upload"), files);
}

function drop(...files: File[]): void {
  fireEvent.drop(document.body, { dataTransfer: { types: ["Files"], files } });
}

function rows(): HTMLElement[] {
  return within(screen.getByRole("list", { name: "Uploads" })).getAllByRole("listitem");
}

describe("uploads", () => {
  it("shows the progress of a file, then its links", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("photo.png", 200));
    expect(requests[0]?.options).toEqual({
      visibility: "public",
      password: "",
      duration: 604800,
      removeMetadata: false,
    });

    requests[0]?.progress(84);
    expect(screen.getByRole("progressbar", { name: "Upload of photo.png" })).toHaveAttribute(
      "aria-valuenow",
      "42",
    );

    requests[0]?.store();
    expect(await screen.findByRole("link", { name: /k2m9x4qd7a/ })).toHaveAttribute(
      "href",
      "https://files.example.com/k2m9x4qd7a.png",
    );
    expect(screen.getByText("200 bytes, public, until January 3, 2027")).toBeVisible();
    expect(screen.getByText("1 file is online")).toBeInTheDocument();
  });

  it("says that the antivirus is checking a file", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("photo.png", 200));
    requests[0]?.progress(200);
    requests[0]?.scan();
    expect(screen.getByText("200 bytes, the antivirus is checking it")).toBeVisible();
    expect(screen.getByRole("progressbar", { name: "Upload of photo.png" })).toHaveAttribute(
      "aria-valuenow",
      "100",
    );
    expect(screen.getByRole("button", { name: "Cancel photo.png" })).toBeVisible();
    requests[0]?.store();
    expect(await screen.findByRole("link", { name: /k2m9x4qd7a/ })).toBeVisible();
  });

  it("copies the link, and leads to the page that deletes the file", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("photo.png"));
    requests[0]?.store();

    await user.click(await screen.findByRole("button", { name: "Copy link of photo.png" }));
    expect(await navigator.clipboard.readText()).toBe("https://files.example.com/k2m9x4qd7a.png");
    expect(await screen.findByRole("button", { name: "Copied" })).toBeVisible();

    const deletion = screen.getByRole("link", { name: "Delete file photo.png" });
    expect(deletion).toHaveAttribute("href", "https://example.com/delete#q7v1c8zt3hn5w0rp2ykd");
    expect(deletion).toHaveAttribute("target", "_blank"); // the other uploads go on
  });

  it("says when the browser refuses to copy", async () => {
    const { requests, send } = server();
    const user = await show(send);
    vi.spyOn(navigator.clipboard, "writeText").mockRejectedValue(new Error("refused"));
    await choose(user, file("photo.png"));
    requests[0]?.store();
    await user.click(await screen.findByRole("button", { name: "Copy link of photo.png" }));
    expect(await screen.findByRole("button", { name: "Not copied" })).toBeVisible();
  });

  it("sends one file at a time, the first one first", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("one.txt"), file("two.txt"));
    expect(requests.map(({ name }) => name)).toEqual(["one.txt"]);
    expect(rows()[0]).toHaveTextContent("two.txt");
    expect(rows()[0]).toHaveTextContent("4 bytes, waiting");

    requests[0]?.store();
    await waitFor(() => expect(requests.map(({ name }) => name)).toEqual(["one.txt", "two.txt"]));
  });

  it("goes on with the next file after a refusal", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("setup.exe"), file("two.txt"));
    requests[0]?.refuse("This site does not accept files of this type.");
    expect(await screen.findByText("This site does not accept files of this type.")).toBeVisible();
    await waitFor(() => expect(requests).toHaveLength(2));
  });

  it("stops a file and goes on with the next one", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("one.txt"), file("two.txt"), file("three.txt"));
    await user.click(screen.getByRole("button", { name: "Cancel two.txt" }));
    await user.click(screen.getByRole("button", { name: "Cancel one.txt" }));
    expect(requests[0]?.signal.aborted).toBe(true);
    await waitFor(() => expect(requests.map(({ name }) => name)).toEqual(["one.txt", "three.txt"]));
    expect(rows()).toHaveLength(1);
  });

  it("does not send a file that is too large", async () => {
    const { requests, send } = server();
    const { limits, ...config } = mockConfig();
    const anonymous = { ...limits.anonymous, max_size: 1000 };
    const user = await show(send, { ...config, limits: { ...limits, anonymous } });
    await choose(user, file("video.mp4", 1001), file("exact.bin", 1000));
    expect(screen.getByText("This file is larger than 1 kB, the maximum here.")).toBeVisible();
    expect(requests.map(({ name }) => name)).toEqual(["exact.bin"]);
  });

  it("takes a file out of the list", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("photo.png"));
    requests[0]?.store();
    await user.click(await screen.findByRole("button", { name: "Remove photo.png from the list" }));
    expect(screen.queryByRole("list", { name: "Uploads" })).not.toBeInTheDocument();
  });

  it("clears the list once nothing runs", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await choose(user, file("one.txt"), file("two.txt"));
    requests[0]?.store();
    await waitFor(() => expect(requests).toHaveLength(2));
    expect(screen.queryByRole("button", { name: "Clear the list" })).not.toBeInTheDocument();
    requests[1]?.refuse("The storage is full.");
    await user.click(await screen.findByRole("button", { name: "Clear the list" }));
    expect(screen.queryByRole("list", { name: "Uploads" })).not.toBeInTheDocument();
  });

  it("brings the last added file into view, and only then", async () => {
    const { send } = server();
    const user = await show(send);
    const scroll = vi.spyOn(Element.prototype, "scrollIntoView");
    await choose(user, file("one.txt"), file("two.txt"));
    expect(scroll.mock.contexts).toEqual([rows()[0]]);
    await user.click(screen.getByRole("button", { name: "Cancel two.txt" }));
    expect(scroll).toHaveBeenCalledTimes(1);
  });

  it("takes the files dropped on the page", async () => {
    const { requests, send } = server();
    await show(send);
    fireEvent.dragOver(document.body, { dataTransfer: { types: ["Files"] } });
    expect(screen.getByRole("button", { name: "Drop the files to upload them" })).toBeVisible();
    drop(file("dropped.txt"));
    await waitFor(() => expect(requests[0]?.name).toBe("dropped.txt"));
    expect(screen.getByRole("button", { name: /^Choose files/ })).toBeVisible();
  });
});

describe("options", () => {
  it("says what applies to the next files, and opens to change it", async () => {
    const user = await show(server().send);
    const button = screen.getByRole("button", { name: "Options Public, 7 days, no password" });
    expect(button).toHaveAttribute("aria-expanded", "false");
    expect(screen.queryByRole("radiogroup")).not.toBeInTheDocument();

    await user.click(button);
    expect(button).toHaveAttribute("aria-expanded", "true");
    const access = within(screen.getByRole("radiogroup", { name: "Who can open" }));
    expect(access.getByRole("radio", { name: "Public" })).toBeChecked();
    expect(screen.getByRole("combobox", { name: "Keep for" })).toHaveDisplayValue("7 days");
    expect(screen.getByText(/^Public: anyone with the link/)).toBeVisible();

    await user.click(access.getByRole("radio", { name: "Private" }));
    expect(button).toHaveAccessibleName("Options Private, 7 days, with a password");
    expect(screen.getByText(/^Private: the password hides/)).toBeVisible();
    await user.click(button);
    expect(screen.queryByRole("radiogroup")).not.toBeInTheDocument();
  });

  it("opens the options when a password is missing", async () => {
    const user = await show(server().send);
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    await user.click(screen.getByRole("radio", { name: "Private" }));
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    drop(file("diary.txt"));
    expect(screen.getByLabelText("Password")).toHaveFocus();
  });

  it("asks for a password before it sends a private file", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    await user.click(screen.getByRole("radio", { name: "Private" }));
    await user.type(screen.getByLabelText("Password"), "short");
    drop(file("diary.txt"));
    expect(requests).toHaveLength(0);
    expect(screen.getByRole("alert")).toHaveTextContent("at least 8 characters");
    expect(screen.getByLabelText("Password")).toHaveFocus();

    await user.type(screen.getByLabelText("Password"), " but longer");
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Upload 1 file" }));
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(requests[0]?.name).toBe("diary.txt");
    expect(requests[0]?.options).toMatchObject({
      visibility: "private",
      password: "short but longer",
    });
  });

  it("keeps the files that wait for a password, and sends them with Enter", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    await user.click(screen.getByRole("radio", { name: "Private" }));
    drop(file("one.txt"));
    drop(file("two.txt"));
    expect(screen.getByText("one.txt, two.txt")).toBeVisible();

    await user.keyboard("short{Enter}");
    expect(requests).toHaveLength(0);
    await user.keyboard(" but longer{Enter}");
    await waitFor(() => expect(requests).toHaveLength(1));
    expect(rows()).toHaveLength(2);
    expect(screen.queryByRole("button", { name: /^Upload/ })).not.toBeInTheDocument();
  });

  it("sends the waiting files without a password once they are public", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    await user.click(screen.getByRole("radio", { name: "Private" }));
    drop(file("one.txt"));
    await user.click(screen.getByRole("radio", { name: "Public" }));
    await user.click(screen.getByRole("button", { name: "Upload 1 file" }));
    await waitFor(() => expect(requests[0]?.options.visibility).toBe("public"));
  });

  it("forgets the waiting files after a cancellation", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    await user.click(screen.getByRole("radio", { name: "Private" }));
    drop(file("one.txt"));
    await user.click(screen.getByRole("button", { name: "Cancel 1 file" }));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
    expect(screen.getByLabelText("Password")).toHaveFocus();
    await user.keyboard("long enough{Enter}");
    expect(requests).toHaveLength(0);
  });

  it("sends the duration and the choice about metadata", async () => {
    const { requests, send } = server();
    const user = await show(send);
    await user.click(screen.getByRole("button", { name: /^Options/ }));
    expect(screen.queryByRole("option", { name: "Permanent" })).not.toBeInTheDocument();
    await user.selectOptions(screen.getByLabelText("Keep for"), "1 day");
    await user.click(screen.getByRole("radio", { name: "Remove" }));
    await choose(user, file("photo.png"));
    expect(requests[0]?.options).toMatchObject({ duration: 86400, removeMetadata: true });
  });
});

describe("site settings", () => {
  it("offers to log in when anonymous uploads are closed", async () => {
    const { requests, send } = server();
    await show(send, mockConfig({ anonymous_uploads: false }));
    expect(screen.getByRole("link", { name: "Log in to upload files" })).toBeVisible();
    expect(screen.queryByRole("button", { name: /^Options/ })).not.toBeInTheDocument();
    drop(file("dropped.txt"));
    expect(requests).toHaveLength(0);
  });

  it("links to the pages that the site has", async () => {
    await show(server().send, mockConfig({ pages: ["faq"], registration_mode: "open" }));
    const links = within(screen.getByRole("navigation", { name: "Site" })).getAllByRole("link");
    expect(links.map((link) => link.textContent)).toEqual([
      "Log in",
      "Register",
      "FAQ",
      "API",
      "Source code",
    ]);
  });

  it.each([
    ["open", true],
    ["invite", true],
    ["disabled", false],
  ] as const)("shows if people can register in the mode %s", async (registration_mode, shown) => {
    await show(server().send, mockConfig({ registration_mode }));
    const links = within(screen.getByRole("navigation", { name: "Site" }));
    expect(links.queryAllByRole("link", { name: "Register" })).toHaveLength(shown ? 1 : 0);
  });
});

describe("captcha", () => {
  const config = mockConfig({
    captcha: { provider: "turnstile", site_key: "site key", uploads: 3 },
  });

  beforeEach(() => {
    // Chrome answers with a promise, which an effect must not return.
    vi.spyOn(Element.prototype, "scrollIntoView").mockImplementation(() => Promise.resolve());
    fakeCaptcha();
  });

  it("asks for a captcha when the server needs one, then goes on with the same file", async () => {
    const { requests, send } = server();
    const solve = vi.fn<SolveCaptcha>().mockResolvedValue();
    const user = await show(send, config, solve);
    expect(screen.queryByRole("region", { name: "Captcha" })).not.toBeInTheDocument();
    await choose(user, file("one.txt"), file("two.txt"));
    requests[0]?.askCaptcha();

    const step = await screen.findByRole("region", { name: "Captcha" });
    expect(step).toHaveTextContent("It is enough for 3 files.");
    expect(screen.getByText("Solve the captcha to start the upload")).toBeInTheDocument();
    expect(rows()[1]).toHaveTextContent("4 bytes, waiting");
    expect(requests).toHaveLength(1);

    await user.click(await screen.findByRole("button", { name: "I am human" }));
    expect(solve).toHaveBeenCalledExactlyOnceWith("the token");
    await waitFor(() => expect(requests.map(({ name }) => name)).toEqual(["one.txt", "one.txt"]));
    await waitFor(() =>
      expect(screen.queryByRole("region", { name: "Captcha" })).not.toBeInTheDocument(),
    );
    requests[1]?.store();
    await waitFor(() => expect(requests.at(-1)?.name).toBe("two.txt"));
  });

  it("shows why a captcha was refused, and takes another one", async () => {
    const { requests, send } = server();
    const solve = vi
      .fn<SolveCaptcha>()
      .mockRejectedValueOnce(new Error("Solve a new captcha."))
      .mockResolvedValue();
    const user = await show(send, config, solve);
    await choose(user, file("one.txt"));
    requests[0]?.askCaptcha();
    await user.click(await screen.findByRole("button", { name: "I am human" }));
    expect(await screen.findByText("Solve a new captcha.")).toHaveRole("alert");
    expect(requests).toHaveLength(1);
    await user.click(await screen.findByRole("button", { name: "I am human" }));
    await waitFor(() => expect(requests).toHaveLength(2));
  });

  it("removes the captcha with the file that needs it", async () => {
    const { requests, send } = server();
    const user = await show(send, config);
    await choose(user, file("one.txt"));
    requests[0]?.askCaptcha();
    await screen.findByRole("region", { name: "Captcha" });
    await user.click(screen.getByRole("button", { name: "Cancel one.txt" }));
    await waitFor(() =>
      expect(screen.queryByRole("region", { name: "Captcha" })).not.toBeInTheDocument(),
    );
    expect(requests).toHaveLength(1);
  });
});
