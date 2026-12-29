import { afterEach, describe, expect, test } from "bun:test";

import { type Job } from "../components/ConversionQueue";
import { type Conversion, type ResultFile, type Upload } from "./conversions";
import { createToolRunner, findUpload } from "./toolRun";

const originalFetch = globalThis.fetch;
const originalXHR = globalThis.XMLHttpRequest;
const originalEventSource = globalThis.EventSource;

class FakeEventSource {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;

  static instances: FakeEventSource[] = [];

  readonly url: string;
  readyState = FakeEventSource.OPEN;
  closedCount = 0;
  onerror: ((event: Event) => void) | null = null;
  private listeners = new Map<string, Array<(event: MessageEvent<string>) => void>>();

  constructor(url: string) {
    this.url = url;
    FakeEventSource.instances.push(this);
  }

  addEventListener(type: string, listener: (event: MessageEvent<string>) => void): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  emit(type: string, data: string): void {
    for (const listener of this.listeners.get(type) ?? []) {
      listener({ data } as MessageEvent<string>);
    }
  }

  close(): void {
    this.readyState = FakeEventSource.CLOSED;
    this.closedCount++;
  }
}

class ControllableXHR {
  static mode: "immediate" | "manual" = "immediate";
  static pending: ControllableXHR[] = [];

  status = 0;
  responseText = "";
  aborted = false;
  upload: { onprogress: ((event: { lengthComputable: boolean; loaded: number }) => void) | null } = {
    onprogress: null,
  };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  onabort: (() => void) | null = null;

  open(): void {}
  setRequestHeader(): void {}

  send(): void {
    if (ControllableXHR.mode === "immediate") {
      this.status = 204;
      this.onload?.();
    } else {
      ControllableXHR.pending.push(this);
    }
  }

  finish(): void {
    this.status = 204;
    this.onload?.();
  }

  abort(): void {
    this.aborted = true;
    this.onabort?.();
  }
}

function makeConversion(id: string, overrides: Partial<Conversion> = {}): Conversion {
  return {
    id,
    tool: "pixels-to-svg",
    status: "pending",
    progress: 0,
    phase: "",
    bytes_in: 10,
    bytes_out: 0,
    error_type: "",
    error_message: "",
    note: "",
    started_at: null,
    finished_at: null,
    expires_at: "2026-12-29T00:05:00Z",
    created_at: "2026-12-29T00:00:00Z",
    ...overrides,
  };
}

function makeUpload(id: string, name: string, size_bytes: number): Upload {
  return {
    id,
    name,
    mime: "image/png",
    size_bytes,
    expires_at: "2026-12-29T00:05:00Z",
    created_at: "2026-12-29T00:00:00Z",
  };
}

afterEach(() => {
  globalThis.fetch = originalFetch;
  globalThis.XMLHttpRequest = originalXHR;
  globalThis.EventSource = originalEventSource;
  FakeEventSource.instances = [];
  ControllableXHR.mode = "immediate";
  ControllableXHR.pending = [];
});

describe("findUpload()", () => {
  test("never claims the same upload ID twice for concurrent identical uploads", async () => {
    const serverUploads = [
      makeUpload("up-2", "sprite.png", 128),
      makeUpload("up-1", "sprite.png", 128),
    ];

    globalThis.fetch = (async () =>
      new Response(JSON.stringify({ data: serverUploads }), { status: 200 })) as unknown as typeof fetch;

    const claimed = new Set<string>();
    const file = new File([new Uint8Array(128)], "sprite.png");

    const [first, second, third] = await Promise.all([
      findUpload(file, claimed),
      findUpload(file, claimed),
      findUpload(file, claimed),
    ]);

    expect(first).toBe("up-2");
    expect(second).toBe("up-1");
    expect(third).toBeUndefined();
    expect(claimed.size).toBe(2);
  });

  test("matches by filename stem when the server rewrites the extension", async () => {
    globalThis.fetch = (async () =>
      new Response(
        JSON.stringify({ data: [makeUpload("up-ext", "photo.jpg", 64)] }),
        { status: 200 },
      )) as unknown as typeof fetch;

    const id = await findUpload({ name: "photo.jpeg", size: 64 }, new Set());
    expect(id).toBe("up-ext");
  });
});

describe("createToolRunner() lifecycle", () => {
  test("aborts an in-flight upload on cancelUpload and never submits or opens EventSource", async () => {
    ControllableXHR.mode = "manual";
    globalThis.XMLHttpRequest = ControllableXHR as unknown as typeof XMLHttpRequest;
    globalThis.EventSource = FakeEventSource as unknown as typeof EventSource;
    globalThis.fetch = (async () =>
      new Response(null, { status: 201, headers: { Location: "/files/up-cancel" } })) as unknown as typeof fetch;

    const jobs: Job[] = [];
    let submitted = 0;

    const runner = createToolRunner(() => ({
      tusPath: "/files/",
      submit: async () => {
        submitted++;

        return makeConversion("c-never");
      },
      fields: [],
      prepend: (job) => jobs.unshift(job),
      patch: (key, changes) => {
        const index = jobs.findIndex((j) => j.key === key);
        if (index >= 0) jobs[index] = { ...jobs[index]!, ...changes };
      },
      drop: (key) => {
        const index = jobs.findIndex((j) => j.key === key);
        if (index >= 0) jobs.splice(index, 1);
      },
    }));

    const pending = runner.start(new File(["hello"], "art.png"));
    await Promise.resolve();
    await Promise.resolve();

    expect(jobs).toHaveLength(1);
    expect(jobs[0]!.stage).toBe("uploading");
    expect(ControllableXHR.pending).toHaveLength(1);

    jobs[0]!.cancelUpload?.();
    await pending;

    expect(ControllableXHR.pending[0]!.aborted).toBe(true);
    expect(jobs[0]!.stage).toBe("cancelled");
    expect(submitted).toBe(0);
    expect(FakeEventSource.instances).toHaveLength(0);
  });

  test("aborts active uploads and closes active EventSources on dispose() without post-unmount leaks", async () => {
    ControllableXHR.mode = "manual";
    globalThis.XMLHttpRequest = ControllableXHR as unknown as typeof XMLHttpRequest;
    globalThis.EventSource = FakeEventSource as unknown as typeof EventSource;

    const file = new File(["payload"], "sheet.png");
    const uploadRecord = makeUpload("up-live", "sheet.png", file.size);
    const finishedConversion = makeConversion("conv-live", {
      status: "finished",
      bytes_out: 4,
      note: "12 frames packed",
    });
    const resultFiles: ResultFile[] = [
      {
        name: "sheet.zip",
        mime: "application/zip",
        size_bytes: 4,
        url: "/downloads/sheet.zip",
        expires_at: "2026-12-29T00:05:00Z",
      },
    ];

    globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
      const url = String(input);

      if (init?.method === "POST" && url === "/files/") {
        return new Response(null, { status: 201, headers: { Location: "/files/up-live" } });
      }

      if (url === "/api/v1/uploads") {
        return new Response(JSON.stringify({ data: [uploadRecord] }), { status: 200 });
      }

      if (url === "/api/v1/conversions/conv-live") {
        return new Response(JSON.stringify(finishedConversion), { status: 200 });
      }

      if (url === "/api/v1/conversions/conv-live/result") {
        return new Response(JSON.stringify({ data: resultFiles }), { status: 200 });
      }

      return new Response(null, { status: 404 });
    }) as unknown as typeof fetch;

    const jobs: Job[] = [];
    const collectedResults: Record<string, ResultFile[]> = {};

    const runner = createToolRunner(() => ({
      tusPath: "/files/",
      submit: async () => makeConversion("conv-live"),
      fields: [],
      prepend: (job) => jobs.unshift(job),
      patch: (key, changes) => {
        const index = jobs.findIndex((j) => j.key === key);
        if (index >= 0) jobs[index] = { ...jobs[index]!, ...changes };
      },
      drop: (key) => {
        const index = jobs.findIndex((j) => j.key === key);
        if (index >= 0) jobs.splice(index, 1);
      },
      onResults: (key, files) => {
        collectedResults[key] = files;
      },
    }));

    // Start first job and let its upload finish so an EventSource is opened.
    const first = runner.start(file);
    await Promise.resolve();
    await Promise.resolve();
    ControllableXHR.pending[0]!.finish();
    await first;

    expect(FakeEventSource.instances).toHaveLength(1);
    const activeStream = FakeEventSource.instances[0]!;

    // Start a second job that stays mid-upload when dispose() fires.
    const second = runner.start(new File(["other"], "other.png"));
    await Promise.resolve();
    await Promise.resolve();
    expect(ControllableXHR.pending).toHaveLength(2);

    // Unmount: both the in-flight upload and the active SSE watcher must stop.
    runner.dispose();
    await second;

    expect(ControllableXHR.pending[1]!.aborted).toBe(true);
    expect(activeStream.closedCount).toBe(1);
    expect(FakeEventSource.instances).toHaveLength(1);
    expect(Object.keys(collectedResults)).toHaveLength(0);
  });

  test("does not open EventSource if cancelled while submitting and cancels server conversion", async () => {
    ControllableXHR.mode = "immediate";
    globalThis.XMLHttpRequest = ControllableXHR as unknown as typeof XMLHttpRequest;
    globalThis.EventSource = FakeEventSource as unknown as typeof EventSource;

    const file = new File(["bytes"], "video.mp4");
    const deleted: string[] = [];

    globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
      const url = String(input);

      if (init?.method === "POST" && url === "/files/") {
        return new Response(null, { status: 201, headers: { Location: "/files/up-sub" } });
      }

      if (url === "/api/v1/uploads") {
        return new Response(
          JSON.stringify({ data: [makeUpload("up-sub", "video.mp4", file.size)] }),
          { status: 200 },
        );
      }

      if (init?.method === "DELETE") {
        deleted.push(url);

        return new Response(null, { status: 204 });
      }

      return new Response(null, { status: 404 });
    }) as unknown as typeof fetch;

    const jobs: Job[] = [];
    let resolveSubmit!: (conversion: Conversion) => void;

    const runner = createToolRunner(() => ({
      tusPath: "/files/",
      submit: () =>
        new Promise<Conversion>((resolve) => {
          resolveSubmit = resolve;
        }),
      fields: [],
      prepend: (job) => jobs.unshift(job),
      patch: (key, changes) => {
        const index = jobs.findIndex((j) => j.key === key);
        if (index >= 0) jobs[index] = { ...jobs[index]!, ...changes };
      },
      drop: () => undefined,
    }));

    const pending = runner.start(file);

    // Wait until submit() has been entered.
    for (let i = 0; i < 10 && !resolveSubmit; i++) {
      await Promise.resolve();
    }

    expect(jobs[0]!.stage).toBe("submitting");
    jobs[0]!.cancelUpload?.();

    resolveSubmit(makeConversion("conv-late"));
    await pending;

    expect(FakeEventSource.instances).toHaveLength(0);
    expect(deleted).toEqual(["/api/v1/conversions/conv-late"]);
  });
});
