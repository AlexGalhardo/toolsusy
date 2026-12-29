import { useMemo, useState } from "react";

import Icon from "./Icon";
import {
  actorBadgeMeta,
  filterHistoryItems,
  formatExactDateTime,
  formatRelativeTime,
  formatRunDuration,
  formatSizeDelta,
  isSafeHttpUrl,
  type HistoryActorFilter,
  type HistoryItem,
  type HistoryStatusFilter,
} from "../lib/history";

interface Props {
  items: HistoryItem[];
}

const statusFilters: { id: HistoryStatusFilter; label: string }[] = [
  { id: "all", label: "All" },
  { id: "done", label: "Done" },
  { id: "failed", label: "Failed" },
];

const actorFilters: { id: HistoryActorFilter; label: string }[] = [
  { id: "all", label: "All actors" },
  { id: "human", label: "Human" },
  { id: "agent", label: "Agent" },
  { id: "rpa", label: "RPA" },
  { id: "cli", label: "CLI" },
];

/**
 * HistorySection displays recent conversion and API Client runs with exact
 * localized date/time + relative hint, actor attribution badge, duration,
 * size delta, and http(s)-validated Copy link + Open site actions (Plan 020).
 */
export default function HistorySection({ items }: Props): React.ReactElement {
  const [status, setStatus] = useState<HistoryStatusFilter>("all");
  const [actor, setActor] = useState<HistoryActorFilter>("all");
  const [query, setQuery] = useState("");
  const [copiedId, setCopiedId] = useState<string | null>(null);

  const filtered = useMemo(
    () => filterHistoryItems(items, { status, actor, query }),
    [items, status, actor, query],
  );

  const copyLink = async (id: string, url: string): Promise<void> => {
    try {
      await navigator.clipboard.writeText(url);
      setCopiedId(id);
      window.setTimeout(() => setCopiedId((cur) => (cur === id ? null : cur)), 2000);
    } catch {
      // Clipboard denied: ignore silently.
    }
  };

  return (
    <section className="mt-8 rounded-panel border border-edge bg-raised p-5">
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div>
          <h2 className="text-lg font-medium">Recent activity</h2>
          <p className="mt-1 text-sm text-ink-soft">
            Conversions and API Client runs with exact timestamps, actor attribution, duration, and
            size deltas.
          </p>
        </div>
        <span className="tabular text-xs text-ink-faint">
          {filtered.length} of {items.length}
        </span>
      </div>

      <div className="mt-4 flex flex-wrap items-center gap-2">
        <div role="group" aria-label="Filter by status" className="inline-flex rounded-field border border-edge bg-sunken p-0.5">
          {statusFilters.map((f) => (
            <button
              key={f.id}
              type="button"
              onClick={() => setStatus(f.id)}
              className={`rounded-md px-2.5 py-1 text-xs font-medium transition-colors duration-100 ${
                status === f.id ? "bg-raised text-ink shadow-xs" : "text-ink-soft hover:text-ink"
              }`}
            >
              {f.label}
            </button>
          ))}
        </div>

        <div role="group" aria-label="Filter by actor" className="inline-flex flex-wrap rounded-field border border-edge bg-sunken p-0.5">
          {actorFilters.map((f) => (
            <button
              key={f.id}
              type="button"
              onClick={() => setActor(f.id)}
              className={`rounded-md px-2.5 py-1 text-xs font-medium transition-colors duration-100 ${
                actor === f.id ? "bg-raised text-ink shadow-xs" : "text-ink-soft hover:text-ink"
              }`}
            >
              {f.label}
            </button>
          ))}
        </div>

        <input
          type="search"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="Filter by tool, URL, actor…"
          aria-label="Search history"
          className="min-w-44 flex-1 rounded-field border border-edge bg-sunken px-3 py-1.5 text-sm text-ink placeholder:text-ink-faint focus:border-signal focus:outline-none"
        />
      </div>

      {filtered.length === 0 ? (
        <p className="mt-4 rounded-field border border-edge bg-sunken px-3 py-4 text-sm text-ink-soft">
          {items.length === 0
            ? "No conversions or API requests recorded yet."
            : "No history entries match the current filters."}
        </p>
      ) : (
        <div className="mt-4 overflow-x-auto">
          <table className="w-full border-collapse text-left text-sm">
            <thead>
              <tr className="border-b border-edge text-xs uppercase tracking-[0.06em] text-ink-faint">
                <th className="py-2 pr-3 font-semibold">Date &amp; time</th>
                <th className="py-2 pr-3 font-semibold">Actor</th>
                <th className="py-2 pr-3 font-semibold">Action</th>
                <th className="py-2 pr-3 font-semibold">Metrics</th>
                <th className="py-2 text-right font-semibold">Links</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-edge">
              {filtered.map((item) => {
                const actorMeta = actorBadgeMeta(item.actor_kind);
                const safeUrl = isSafeHttpUrl(item.source_url) ? item.source_url : null;
                const statusClass =
                  item.status === "finished"
                    ? "border-ok/30 bg-ok-soft text-ok"
                    : item.status === "error" || item.status === "cancelled"
                      ? "border-bad/30 bg-bad-soft text-bad"
                      : "border-warn/30 bg-warn-soft text-warn";

                return (
                  <tr key={`${item.kind}-${item.id}`} className="align-top">
                    <td className="py-3 pr-3 whitespace-nowrap">
                      <div className="tabular text-xs font-medium text-ink">
                        {formatExactDateTime(item.created_at)}
                      </div>
                      <div className="tabular text-xs text-ink-faint">
                        {formatRelativeTime(item.created_at)}
                      </div>
                    </td>

                    <td className="py-3 pr-3 whitespace-nowrap">
                      <span
                        className={`inline-flex items-center rounded-full border px-2 py-0.5 text-[0.6875rem] font-semibold uppercase tracking-[0.06em] ${actorMeta.className}`}
                      >
                        {actorMeta.label}
                      </span>
                      {item.actor_label && (
                        <div className="mt-0.5 text-xs text-ink-faint">{item.actor_label}</div>
                      )}
                    </td>

                    <td className="py-3 pr-3">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="font-medium text-ink">
                          {item.kind === "api" && item.method
                            ? `${item.method} ${(item.protocol ?? "rest").toUpperCase()}`
                            : item.tool}
                        </span>
                        <span
                          className={`rounded-full border px-2 py-0.5 text-[0.6875rem] font-semibold uppercase tracking-[0.06em] ${statusClass}`}
                        >
                          {item.kind === "api" && item.status_code ? item.status_code : item.status}
                        </span>
                      </div>

                      {safeUrl && (
                        <p className="tabular mt-1 max-w-xs truncate text-xs text-ink-soft" title={safeUrl}>
                          {safeUrl}
                        </p>
                      )}
                      {item.note && <p className="mt-0.5 text-xs text-ink-soft">{item.note}</p>}
                      {item.error_message && (
                        <p className="mt-0.5 text-xs text-bad">{item.error_message}</p>
                      )}
                    </td>

                    <td className="tabular py-3 pr-3 whitespace-nowrap text-xs text-ink-soft">
                      <div>{formatRunDuration(item.duration_ms)}</div>
                      <div className="text-ink-faint">
                        {formatSizeDelta(item.bytes_in, item.bytes_out)}
                      </div>
                    </td>

                    <td className="py-3 text-right whitespace-nowrap">
                      {safeUrl ? (
                        <div className="inline-flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={() => void copyLink(item.id, safeUrl)}
                            className="inline-flex items-center gap-1 rounded-field border border-edge bg-sunken px-2 py-1 text-xs font-medium text-ink transition-colors duration-100 hover:bg-surface"
                          >
                            <Icon name="copy" className="size-3.5" />
                            {copiedId === item.id ? "Copied" : "Copy link"}
                          </button>
                          <a
                            href={safeUrl}
                            target="_blank"
                            rel="noopener noreferrer"
                            className="inline-flex items-center gap-1 rounded-field border border-edge bg-sunken px-2 py-1 text-xs font-medium text-signal transition-colors duration-100 hover:bg-surface"
                          >
                            <Icon name="external" className="size-3.5" />
                            Open site
                          </a>
                        </div>
                      ) : (
                        <span className="text-xs text-ink-faint">—</span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}
