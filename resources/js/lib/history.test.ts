import { expect, test } from "bun:test";

import {
  actorBadgeMeta,
  filterHistoryItems,
  formatExactDateTime,
  formatRelativeTime,
  formatRunDuration,
  formatSizeDelta,
  isSafeHttpUrl,
  type HistoryItem,
} from "./history";

test("isSafeHttpUrl permits http/https and rejects javascript, file, data, and invalid URLs", () => {
  expect(isSafeHttpUrl("https://api.example.com/v1/users")).toBe(true);
  expect(isSafeHttpUrl("http://localhost:8080/health")).toBe(true);

  expect(isSafeHttpUrl("javascript:alert(1)")).toBe(false);
  expect(isSafeHttpUrl("file:///etc/passwd")).toBe(false);
  expect(isSafeHttpUrl("data:text/plain;base64,SGVsbG8=")).toBe(false);
  expect(isSafeHttpUrl("ftp://example.com/file")).toBe(false);
  expect(isSafeHttpUrl("not a url")).toBe(false);
  expect(isSafeHttpUrl("")).toBe(false);
});

test("formatExactDateTime and formatRelativeTime produce tabular timestamp and relative hint", () => {
  const iso = "2026-12-29T15:28:14Z";
  const exact = formatExactDateTime(iso);
  expect(exact).toMatch(/^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/);

  const baseMs = new Date(iso).getTime();
  expect(formatRelativeTime(iso, baseMs + 10_000)).toBe("just now");
  expect(formatRelativeTime(iso, baseMs + 120_000)).toBe("2m ago");
  expect(formatRelativeTime(iso, baseMs + 3 * 3600_000)).toBe("3h ago");
  expect(formatRelativeTime(iso, baseMs + 4 * 86_400_000)).toBe("4d ago");
});

test("formatRunDuration and formatSizeDelta format durations and byte savings cleanly", () => {
  expect(formatRunDuration(0)).toBe("—");
  expect(formatRunDuration(240)).toBe("240 ms");
  expect(formatRunDuration(1420)).toBe("1.4 s");
  expect(formatRunDuration(135_000)).toBe("2m 15s");

  expect(formatSizeDelta(1024 * 1024 * 4, 1024 * 1024)).toBe("4.0 MiB → 1.0 MiB · -75%");
  expect(formatSizeDelta(0, 2048)).toBe("2.0 KiB");
  expect(formatSizeDelta(0, 0)).toBe("—");
});

test("actorBadgeMeta and filterHistoryItems classify and filter entries accurately", () => {
  expect(actorBadgeMeta("human").label).toBe("Human");
  expect(actorBadgeMeta("agent").label).toBe("Agent");
  expect(actorBadgeMeta("rpa").label).toBe("RPA");
  expect(actorBadgeMeta("cli").label).toBe("CLI");

  const items: HistoryItem[] = [
    {
      id: "1",
      kind: "conversion",
      tool: "video-download",
      status: "finished",
      actor_kind: "human",
      actor_label: "Web",
      source_url: "https://example.com/watch",
      duration_ms: 1500,
      bytes_in: 1000,
      bytes_out: 400,
      created_at: "2026-12-29T15:00:00Z",
    },
    {
      id: "2",
      kind: "api",
      tool: "api-client",
      protocol: "graphql",
      method: "POST",
      status: "error",
      status_code: 500,
      actor_kind: "agent",
      actor_label: "desktop-mcp",
      source_url: "https://api.example.com/graphql",
      duration_ms: 210,
      bytes_in: 0,
      bytes_out: 128,
      created_at: "2026-12-29T15:10:00Z",
    },
  ];

  expect(filterHistoryItems(items, { status: "done", actor: "all", query: "" })).toHaveLength(1);
  expect(filterHistoryItems(items, { status: "failed", actor: "agent", query: "graphql" })).toHaveLength(1);
  expect(filterHistoryItems(items, { status: "all", actor: "rpa", query: "" })).toHaveLength(0);
});
