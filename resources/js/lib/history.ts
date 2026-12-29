import { formatBytes, savedPercent } from "./conversions";

/** ActorKind mirrors Plan 020 actor attribution values. */
export type ActorKind = "human" | "agent" | "rpa" | "cli" | "bot";

/** HistoryItem mirrors account.historyItemView from GET /account. */
export interface HistoryItem {
  id: string;
  kind: "conversion" | "api";
  tool: string;
  protocol?: string;
  method?: string;
  status: string;
  status_code?: number;
  actor_kind: string;
  actor_label: string;
  source_url?: string;
  duration_ms: number;
  bytes_in: number;
  bytes_out: number;
  note?: string;
  error_message?: string;
  created_at: string;
}

export type HistoryStatusFilter = "all" | "done" | "failed";
export type HistoryActorFilter = "all" | "human" | "agent" | "rpa" | "cli";

/**
 * isSafeHttpUrl strictly allows only http:// and https:// URLs with a non-empty
 * host, blocking javascript:, file:, data:, mailto:, and malformed strings.
 */
export function isSafeHttpUrl(raw: string | undefined | null): raw is string {
  if (!raw) return false;
  const trimmed = raw.trim();
  if (!trimmed) return false;

  try {
    const parsed = new URL(trimmed);
    return (parsed.protocol === "http:" || parsed.protocol === "https:") && parsed.hostname.length > 0;
  } catch {
    return false;
  }
}

/**
 * formatExactDateTime renders a localized, tabular-friendly YYYY-MM-DD HH:mm:ss
 * timestamp in the reader's local timezone.
 */
export function formatExactDateTime(iso: string | null | undefined): string {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "—";

  const pad = (n: number): string => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}:${pad(d.getSeconds())}`;
}

/** formatRelativeTime returns a compact relative hint ("just now", "2m ago", "3h ago", "4d ago"). */
export function formatRelativeTime(iso: string | null | undefined, nowMs: number = Date.now()): string {
  if (!iso) return "";
  const at = new Date(iso).getTime();
  if (Number.isNaN(at)) return "";

  const diffSec = Math.max(0, Math.floor((nowMs - at) / 1000));
  if (diffSec < 45) return "just now";

  const mins = Math.floor(diffSec / 60);
  if (mins < 60) return `${mins}m ago`;

  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h ago`;

  const days = Math.floor(hours / 24);
  if (days < 30) return `${days}d ago`;

  const months = Math.floor(days / 30);
  return `${months}mo ago`;
}

/** formatRunDuration renders millisecond durations cleanly ("240 ms", "1.4 s", "2m 12s"). */
export function formatRunDuration(ms: number): string {
  if (!Number.isFinite(ms) || ms <= 0) return "—";
  if (ms < 1000) return `${Math.round(ms)} ms`;

  const secs = ms / 1000;
  if (secs < 60) return `${secs.toFixed(1)} s`;

  const totalSec = Math.round(secs);
  const mins = Math.floor(totalSec / 60);
  const rem = totalSec % 60;
  return rem === 0 ? `${mins}m` : `${mins}m ${rem}s`;
}

/** formatSizeDelta formats input -> output byte deltas and percentage savings. */
export function formatSizeDelta(bytesIn: number, bytesOut: number): string {
  if (bytesIn > 0 && bytesOut > 0) {
    const saved = savedPercent(bytesIn, bytesOut);
    const arrow = `${formatBytes(bytesIn)} → ${formatBytes(bytesOut)}`;
    if (saved !== null) {
      return `${arrow} · -${saved}%`;
    }
    if (bytesOut > bytesIn) {
      const grew = Math.round(((bytesOut - bytesIn) / bytesIn) * 100);
      return `${arrow} · +${grew}%`;
    }
    return arrow;
  }

  if (bytesOut > 0) return formatBytes(bytesOut);
  if (bytesIn > 0) return formatBytes(bytesIn);
  return "—";
}

/** actorBadgeMeta returns accessible label and semantic token classes for an actor kind. */
export function actorBadgeMeta(kind: string): { label: string; className: string } {
  switch (kind.toLowerCase()) {
    case "agent":
      return { label: "Agent", className: "border-signal/30 bg-signal-soft text-signal" };
    case "rpa":
      return { label: "RPA", className: "border-warn/30 bg-warn-soft text-warn" };
    case "cli":
      return { label: "CLI", className: "border-edge bg-sunken text-ink-soft" };
    case "bot":
      return { label: "Bot", className: "border-signal/30 bg-signal-soft text-signal" };
    default:
      return { label: "Human", className: "border-ok/30 bg-ok-soft text-ok" };
  }
}

/** filterHistoryItems applies status, actor, and search filters deterministically. */
export function filterHistoryItems(
  items: HistoryItem[],
  filters: { status: HistoryStatusFilter; actor: HistoryActorFilter; query: string },
): HistoryItem[] {
  const needle = filters.query.trim().toLowerCase();

  return items.filter((item) => {
    if (filters.status === "done" && item.status !== "finished") {
      return false;
    }

    if (filters.status === "failed" && item.status !== "error" && item.status !== "cancelled") {
      return false;
    }

    const kind = (item.actor_kind || "human").toLowerCase();
    if (filters.actor !== "all" && kind !== filters.actor) {
      return false;
    }

    if (!needle) return true;

    const haystack = [
      item.tool,
      item.protocol ?? "",
      item.method ?? "",
      item.actor_kind,
      item.actor_label,
      item.source_url ?? "",
      item.note ?? "",
      item.error_message ?? "",
    ]
      .join(" ")
      .toLowerCase();

    return haystack.includes(needle);
  });
}
