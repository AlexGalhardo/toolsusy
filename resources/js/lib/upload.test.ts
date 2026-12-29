import { afterEach, describe, expect, test } from "bun:test";

import { reasonFromText, upload, UploadError } from "./upload";

test("a plain-text refusal keeps the server's sentence", () => {
  expect(reasonFromText("That file is not a type this tool can read.\n")).toBe(
    "That file is not a type this tool can read.",
  );
});

test("a problem document gives its detail, then its title", () => {
  expect(reasonFromText(JSON.stringify({ title: "Bad", detail: "Too large." }))).toBe("Too large.");
  expect(reasonFromText(JSON.stringify({ title: "Bad" }))).toBe("Bad");
});

test("HTML, an empty body or a long dump is never shown", () => {
  const fallback = "The server refused the file.";
  expect(reasonFromText("<html><body>oops</body></html>")).toBe(fallback);
  expect(reasonFromText("")).toBe(fallback);
  expect(reasonFromText("x".repeat(400))).toBe(fallback);
  expect(reasonFromText("line one\nline two")).toBe(fallback);
});

interface RecordedXHR {
  method: string;
  url: string;
  headers: Record<string, string>;
  body: Blob | null;
  aborted: boolean;
}

class FakeXHR {
  static handler: (xhr: FakeXHR, record: RecordedXHR) => void = () => undefined;
  static instances: RecordedXHR[] = [];

  status = 0;
  responseText = "";
  upload: { onprogress: ((event: { lengthComputable: boolean; loaded: number }) => void) | null } = {
    onprogress: null,
  };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onabort: (() => void) | null = null;

  private record: RecordedXHR = {
    method: "",
    url: "",
    headers: {},
    body: null,
    aborted: false,
  };

  open(method: string, url: string): void {
    this.record.method = method;
    this.record.url = url;
  }

  setRequestHeader(name: string, value: string): void {
    this.record.headers[name] = value;
  }

  send(body: Blob): void {
    this.record.body = body;
    FakeXHR.instances.push(this.record);
    FakeXHR.handler(this, this.record);
  }

  abort(): void {
    this.record.aborted = true;
    this.onabort?.();
  }
}

const originalFetch = globalThis.fetch;
const originalXHR = globalThis.XMLHttpRequest;

afterEach(() => {
  globalThis.fetch = originalFetch;
  globalThis.XMLHttpRequest = originalXHR;
  FakeXHR.instances = [];
  FakeXHR.handler = () => undefined;
});

function installMocks(
  fetchImpl: (input: string | URL | Request, init?: RequestInit) => Promise<Response>,
  xhrImpl: (xhr: FakeXHR, record: RecordedXHR) => void,
): void {
  globalThis.fetch = fetchImpl as unknown as typeof fetch;
  FakeXHR.handler = xhrImpl;
  globalThis.XMLHttpRequest = FakeXHR as unknown as typeof XMLHttpRequest;
}

describe("upload()", () => {
  test("creates a tus resource, sends PATCH with headers, and reports progress", async () => {
    const file = new File(["hello world"], "café.png", { type: "image/png" });
    const fetchCalls: Array<{ url: string; init?: RequestInit }> = [];
    const progress: Array<{ sent: number; total: number }> = [];

    installMocks(
      async (input, init) => {
        fetchCalls.push({ url: String(input), init });

        return new Response(null, {
          status: 201,
          headers: { Location: "/files/up-1" },
        });
      },
      (xhr) => {
        xhr.upload.onprogress?.({ lengthComputable: true, loaded: 5 });
        xhr.status = 204;
        xhr.onload?.();
      },
    );

    await upload({
      endpoint: "/files/",
      file,
      onProgress: (p) => progress.push(p),
    });

    expect(fetchCalls).toHaveLength(1);
    expect(fetchCalls[0]!.url).toBe("/files/");
    expect(fetchCalls[0]!.init?.method).toBe("POST");
    const headers = fetchCalls[0]!.init?.headers as Record<string, string>;
    expect(headers["Tus-Resumable"]).toBe("1.0.0");
    expect(headers["Upload-Length"]).toBe(String(file.size));
    expect(headers["Upload-Metadata"]).toStartWith("filename ");

    expect(FakeXHR.instances).toHaveLength(1);
    const patch = FakeXHR.instances[0]!;
    expect(patch.method).toBe("PATCH");
    expect(patch.url).toBe("/files/up-1");
    expect(patch.headers["Tus-Resumable"]).toBe("1.0.0");
    expect(patch.headers["Upload-Offset"]).toBe("0");
    expect(patch.headers["Content-Type"]).toBe("application/offset+octet-stream");
    expect(patch.body?.size).toBe(file.size);

    expect(progress).toEqual([
      { sent: 5, total: file.size },
      { sent: file.size, total: file.size },
    ]);
  });

  test("resumes from server HEAD Upload-Offset after a dropped connection", async () => {
    const file = new File(["0123456789"], "clip.mp4", { type: "video/mp4" });
    const fetchMethods: string[] = [];
    let attempt = 0;

    installMocks(
      async (_input, init) => {
        fetchMethods.push(init?.method ?? "GET");

        if (init?.method === "POST") {
          return new Response(null, {
            status: 201,
            headers: { Location: "/files/up-resume" },
          });
        }

        return new Response(null, {
          status: 200,
          headers: { "Upload-Offset": "4" },
        });
      },
      (xhr) => {
        attempt++;

        if (attempt === 1) {
          xhr.onerror?.();

          return;
        }

        xhr.status = 204;
        xhr.onload?.();
      },
    );

    await upload({ endpoint: "/files/", file, attempts: 2 });

    expect(fetchMethods).toEqual(["POST", "HEAD"]);
    expect(FakeXHR.instances).toHaveLength(2);
    expect(FakeXHR.instances[0]!.headers["Upload-Offset"]).toBe("0");
    expect(FakeXHR.instances[0]!.body?.size).toBe(10);
    expect(FakeXHR.instances[1]!.headers["Upload-Offset"]).toBe("4");
    expect(FakeXHR.instances[1]!.body?.size).toBe(6);
  });

  test("aborts an in-flight PATCH when AbortSignal fires without retrying", async () => {
    const file = new File(["abcdef"], "frame.png", { type: "image/png" });
    const controller = new AbortController();

    installMocks(
      async () =>
        new Response(null, {
          status: 201,
          headers: { Location: "/files/up-abort" },
        }),
      () => {
        queueMicrotask(() => controller.abort());
      },
    );

    let caught: unknown;
    try {
      await upload({ endpoint: "/files/", file, signal: controller.signal, attempts: 3 });
    } catch (err) {
      caught = err;
    }

    expect(caught).toBeInstanceOf(DOMException);
    expect((caught as DOMException).name).toBe("AbortError");
    expect(FakeXHR.instances).toHaveLength(1);
    expect(FakeXHR.instances[0]!.aborted).toBe(true);
  });

  test("throws UploadError on 4xx refusal during create or PATCH without retrying", async () => {
    const file = new File(["bad"], "bad.exe");

    installMocks(
      async () =>
        new Response(JSON.stringify({ detail: "Executables are not accepted." }), { status: 415 }),
      () => {
        throw new Error("XHR should not run after a create refusal");
      },
    );

    let createErr: unknown;
    try {
      await upload({ endpoint: "/files/", file });
    } catch (err) {
      createErr = err;
    }

    expect(createErr).toBeInstanceOf(UploadError);
    expect((createErr as UploadError).status).toBe(415);
    expect((createErr as UploadError).message).toBe("Executables are not accepted.");
    expect(FakeXHR.instances).toHaveLength(0);

    installMocks(
      async () =>
        new Response(null, {
          status: 201,
          headers: { Location: "/files/up-413" },
        }),
      (xhr) => {
        xhr.status = 413;
        xhr.responseText = JSON.stringify({ detail: "File exceeds the maximum size." });
        xhr.onload?.();
      },
    );

    let patchErr: unknown;
    try {
      await upload({ endpoint: "/files/", file, attempts: 3 });
    } catch (err) {
      patchErr = err;
    }

    expect(patchErr).toBeInstanceOf(UploadError);
    expect((patchErr as UploadError).status).toBe(413);
    expect((patchErr as UploadError).message).toBe("File exceeds the maximum size.");
    expect(FakeXHR.instances).toHaveLength(1);
  });
});
