import { afterEach, describe, expect, test } from "bun:test";

import { ApiError, request, watch, type ProgressEvent } from "./conversions";

const originalFetch = globalThis.fetch;
const originalEventSource = globalThis.EventSource;

class FakeEventSource {
  static readonly CONNECTING = 0;
  static readonly OPEN = 1;
  static readonly CLOSED = 2;

  static instances: FakeEventSource[] = [];

  readonly url: string;
  readonly init: EventSourceInit | undefined;
  readyState = FakeEventSource.OPEN;
  closedCount = 0;
  onerror: ((event: Event) => void) | null = null;

  private listeners = new Map<string, Array<(event: MessageEvent<string>) => void>>();

  constructor(url: string, init?: EventSourceInit) {
    this.url = url;
    this.init = init;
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

afterEach(() => {
  globalThis.fetch = originalFetch;
  globalThis.EventSource = originalEventSource;
  FakeEventSource.instances = [];
});

describe("request()", () => {
  test("parses 200 JSON responses and sets JSON headers appropriately", async () => {
    const calls: Array<{ url: string; init?: RequestInit }> = [];
    globalThis.fetch = (async (input: string | URL | Request, init?: RequestInit) => {
      calls.push({ url: String(input), init });

      return new Response(JSON.stringify({ ok: true }), { status: 200 });
    }) as unknown as typeof fetch;

    const getResult = await request<{ ok: boolean }>("/api/v1/uploads");
    expect(getResult).toEqual({ ok: true });
    expect(calls[0]!.init?.credentials).toBe("same-origin");
    const getHeaders = calls[0]!.init?.headers as Record<string, string>;
    expect(getHeaders.Accept).toBe("application/json");
    expect(getHeaders["Content-Type"]).toBeUndefined();

    await request<{ ok: boolean }>("/api/v1/tools/pixels-to-svg", {
      method: "POST",
      body: JSON.stringify({ file_id: "f1" }),
    });
    const postHeaders = calls[1]!.init?.headers as Record<string, string>;
    expect(postHeaders["Content-Type"]).toBe("application/json");
  });

  test("returns undefined on 204 No Content", async () => {
    globalThis.fetch = (async () => new Response(null, { status: 204 })) as unknown as typeof fetch;

    const result = await request<void>("/api/v1/conversions/c1", { method: "DELETE" });
    expect(result).toBeUndefined();
  });

  test("turns 422 problem documents into ApiError with field lookup via first()", async () => {
    globalThis.fetch = (async () =>
      new Response(
        JSON.stringify({
          title: "Validation failed",
          detail: "One or more fields were refused.",
          errors: {
            "options.to": ["This server cannot write avif.", "Fallback error."],
          },
        }),
        { status: 422 },
      )) as unknown as typeof fetch;

    let caught: unknown;
    try {
      await request("/api/v1/tools/image-convert", { method: "POST", body: "{}" });
    } catch (err) {
      caught = err;
    }

    expect(caught).toBeInstanceOf(ApiError);
    const apiErr = caught as ApiError;
    expect(apiErr.status).toBe(422);
    expect(apiErr.message).toBe("One or more fields were refused.");
    expect(apiErr.first("options.to")).toBe("This server cannot write avif.");
    expect(apiErr.first("missing")).toBeUndefined();
  });

  test("propagates network errors when fetch rejects", async () => {
    globalThis.fetch = (async () => {
      throw new TypeError("Failed to fetch");
    }) as unknown as typeof fetch;

    await expect(request("/api/v1/uploads")).rejects.toThrow("Failed to fetch");
  });
});

describe("watch()", () => {
  test("streams progress events, ignores malformed frames, and auto-closes on terminal status", () => {
    globalThis.EventSource = FakeEventSource as unknown as typeof EventSource;

    const received: ProgressEvent[] = [];
    const errors: Error[] = [];

    const stop = watch(
      "conv/123",
      (event) => received.push(event),
      (err) => errors.push(err),
    );

    expect(FakeEventSource.instances).toHaveLength(1);
    const source = FakeEventSource.instances[0]!;
    expect(source.url).toBe("/api/v1/conversions/conv%2F123/events");
    expect(source.init).toEqual({ withCredentials: true });

    // Malformed frame is ignored without closing.
    source.emit("progress", "{not-json");
    expect(received).toHaveLength(0);
    expect(source.closedCount).toBe(0);

    // Non-final progress event keeps the stream open.
    source.emit(
      "progress",
      JSON.stringify({
        id: 1,
        conversion_id: "conv/123",
        status: "running",
        progress: 40,
        phase: "Encoding",
        message: "",
        at: "2026-12-29T00:00:00Z",
      }),
    );
    expect(received).toHaveLength(1);
    expect(source.closedCount).toBe(0);

    // Terminal event auto-closes the stream.
    source.emit(
      "progress",
      JSON.stringify({
        id: 2,
        conversion_id: "conv/123",
        status: "finished",
        progress: 100,
        phase: "Done",
        message: "",
        at: "2026-12-29T00:00:01Z",
      }),
    );
    expect(received).toHaveLength(2);
    expect(source.closedCount).toBe(1);
    expect(errors).toHaveLength(0);

    // Subsequent manual cleanup is idempotent.
    stop();
    expect(source.closedCount).toBe(1);
  });

  test("only reports stream error when EventSource closes permanently and supports manual stop", () => {
    globalThis.EventSource = FakeEventSource as unknown as typeof EventSource;

    const errors: Error[] = [];
    const stop = watch("conv-2", () => undefined, (err) => errors.push(err));
    const source = FakeEventSource.instances[0]!;

    // Transient reconnect: readyState is CONNECTING, not CLOSED.
    source.readyState = FakeEventSource.CONNECTING;
    source.onerror?.(new Event("error"));
    expect(errors).toHaveLength(0);

    // Permanent close: readyState is CLOSED.
    source.readyState = FakeEventSource.CLOSED;
    source.onerror?.(new Event("error"));
    expect(errors).toHaveLength(1);

    // Fresh watcher stopped manually closes cleanly.
    const stop2 = watch("conv-3", () => undefined);
    const source2 = FakeEventSource.instances[1]!;
    stop2();
    stop2();
    expect(source2.closedCount).toBe(1);
    stop();
  });
});
