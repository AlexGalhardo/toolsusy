import { useMemo, useState } from "react";

import Icon from "../Icon";
import { prettyPrintBody, RESPONSE_PREVIEW_LIMIT, truncatePreview } from "../../lib/apiclient/executor";
import type { ApiResponseView, Protocol, StreamEventItem } from "../../lib/apiclient/types";
import { formatBytes } from "../../lib/conversions";

interface Props {
  protocol: Protocol;
  response: ApiResponseView | null;
  error: string | null;
  sending: boolean;
  streamConnected: boolean;
  streamEvents: StreamEventItem[];
  onClearStream: () => void;
}

/**
 * ResponsePane is the right pane of the 3-pane API Client Workbench:
 * status/timing/size bar, 16 KB capped body preview with Copy/Download full
 * output, response headers table, timing breakdown, and live WS/SSE console.
 */
export default function ResponsePane({
  protocol,
  response,
  error,
  sending,
  streamConnected,
  streamEvents,
  onClearStream,
}: Props): React.ReactElement {
  const [tab, setTab] = useState<"body" | "headers" | "timing">("body");
  const [pretty, setPretty] = useState(true);
  const [copied, setCopied] = useState(false);

  const isStreaming = protocol === "websocket" || protocol === "sse";

  const fullFormatted = useMemo(() => {
    if (!response) return "";
    return pretty ? prettyPrintBody(response.body, response.content_type) : response.body;
  }, [response, pretty]);

  const preview = useMemo(
    () => truncatePreview(fullFormatted, RESPONSE_PREVIEW_LIMIT),
    [fullFormatted],
  );

  const copyFull = async (text: string): Promise<void> => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // ignore
    }
  };

  const downloadFull = (text: string, filename: string, mime = "text/plain;charset=utf-8"): void => {
    const blob = new Blob([text], { type: mime });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
    URL.revokeObjectURL(url);
  };

  if (isStreaming) {
    const allLogText = streamEvents
      .map((e) => `[${e.timestamp}] ${e.direction.toUpperCase()}${e.event ? ` (${e.event})` : ""}: ${e.data}`)
      .join("\n");

    return (
      <section
        aria-label="Stream console"
        className="flex min-w-0 flex-col rounded-panel border border-edge bg-raised"
      >
        <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge px-3 py-2">
          <div className="flex items-center gap-2">
            <span className="label">{protocol === "websocket" ? "WebSocket" : "SSE"} stream</span>
            <span
              className={`rounded-full border px-2 py-0.5 text-[0.6875rem] font-semibold uppercase ${
                streamConnected
                  ? "border-ok/30 bg-ok-soft text-ok"
                  : "border-edge bg-sunken text-ink-faint"
              }`}
            >
              {streamConnected ? "Connected" : "Idle"}
            </span>
          </div>
          <div className="flex items-center gap-1.5">
            {streamEvents.length > 0 && (
              <>
                <button
                  type="button"
                  onClick={() => void copyFull(allLogText)}
                  className="rounded-field border border-edge bg-sunken px-2 py-1 text-xs text-ink hover:bg-surface"
                >
                  {copied ? "Copied" : "Copy log"}
                </button>
                <button
                  type="button"
                  onClick={onClearStream}
                  className="rounded-field border border-edge bg-sunken px-2 py-1 text-xs text-ink-soft hover:text-bad"
                >
                  Clear
                </button>
              </>
            )}
          </div>
        </div>

        {error && (
          <p role="alert" className="m-3 rounded-field border border-bad/30 bg-bad-soft p-3 text-xs text-bad">
            {error}
          </p>
        )}

        <div className="flex-1 overflow-y-auto p-3">
          {streamEvents.length === 0 ? (
            <p className="text-xs text-ink-faint">
              Connect to start receiving live frames or server-sent events.
            </p>
          ) : (
            <ul className="space-y-1.5">
              {streamEvents.map((ev) => (
                <li
                  key={ev.id}
                  className="rounded-field border border-edge bg-sunken p-2 text-xs"
                >
                  <div className="flex items-center justify-between gap-2 text-[0.6875rem]">
                    <span
                      className={`font-semibold uppercase ${
                        ev.direction === "out"
                          ? "text-signal"
                          : ev.direction === "in"
                            ? "text-ok"
                            : "text-ink-faint"
                      }`}
                    >
                      {ev.direction}
                      {ev.event ? ` · ${ev.event}` : ""}
                    </span>
                    <span className="tabular text-ink-faint">{ev.timestamp}</span>
                  </div>
                  <pre className="tabular mt-1 whitespace-pre-wrap break-all text-ink">
                    {ev.data}
                  </pre>
                </li>
              ))}
            </ul>
          )}
        </div>
      </section>
    );
  }

  return (
    <section
      aria-label="Response inspector"
      className="flex min-w-0 flex-col rounded-panel border border-edge bg-raised"
    >
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge px-3 py-2">
        {response ? (
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <span
              className={`tabular rounded-full border px-2 py-0.5 font-semibold ${
                response.status_code >= 200 && response.status_code < 300
                  ? "border-ok/30 bg-ok-soft text-ok"
                  : response.status_code >= 400
                    ? "border-bad/30 bg-bad-soft text-bad"
                    : "border-warn/30 bg-warn-soft text-warn"
              }`}
            >
              {response.status || response.status_code}
            </span>
            <span className="tabular text-ink-soft">{Math.round(response.timing.total_ms)} ms</span>
            <span className="tabular text-ink-soft">{formatBytes(response.size_bytes)}</span>
            <span className="rounded border border-edge bg-sunken px-1.5 py-0.5 text-[0.6875rem] text-ink-faint">
              {response.mode === "relay" ? "Server Relay" : "Direct Browser"}
            </span>
          </div>
        ) : (
          <span className="label">Response</span>
        )}

        {response && (
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => void copyFull(fullFormatted)}
              className="inline-flex items-center gap-1 rounded-field border border-edge bg-sunken px-2 py-1 text-xs font-medium text-ink hover:bg-surface"
            >
              <Icon name="copy" className="size-3.5" />
              {copied ? "Copied" : "Copy"}
            </button>
            <button
              type="button"
              onClick={() =>
                downloadFull(
                  response.body,
                  response.content_type.includes("json") ? "response.json" : "response.txt",
                  response.content_type || "text/plain;charset=utf-8",
                )
              }
              className="inline-flex items-center gap-1 rounded-field border border-edge bg-sunken px-2 py-1 text-xs font-medium text-ink hover:bg-surface"
            >
              <Icon name="download" className="size-3.5" />
              Download
            </button>
          </div>
        )}
      </div>

      {error && (
        <div role="alert" className="m-3 rounded-field border border-bad/30 bg-bad-soft p-3 text-sm text-bad">
          {error}
        </div>
      )}

      {sending && (
        <div className="p-4 text-sm text-ink-soft">Sending request…</div>
      )}

      {!sending && !error && !response && (
        <div className="p-6 text-center text-sm text-ink-faint">
          Press <strong className="text-ink">Send</strong> or{" "}
          <kbd className="rounded border border-edge px-1.5 py-0.5 text-xs">Ctrl/⌘+Enter</kbd> to
          execute the request.
        </div>
      )}

      {!sending && response && (
        <>
          {response.unresolved_vars && response.unresolved_vars.length > 0 && (
            <p className="mx-3 mt-3 rounded-field border border-warn/30 bg-warn-soft px-3 py-2 text-xs text-warn">
              Unresolved variables: {response.unresolved_vars.map((v) => `{{${v}}}`).join(", ")}
            </p>
          )}

          <div className="flex items-center gap-1 border-b border-edge px-3 py-1.5">
            {(
              [
                { id: "body", label: "Body" },
                { id: "headers", label: `Headers (${Object.keys(response.headers).length})` },
                { id: "timing", label: "Timing" },
              ] as const
            ).map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => setTab(t.id)}
                className={`rounded-field px-2.5 py-1 text-xs font-medium ${
                  tab === t.id ? "bg-sunken text-ink" : "text-ink-soft hover:text-ink"
                }`}
              >
                {t.label}
              </button>
            ))}

            {tab === "body" && (
              <label className="ml-auto flex items-center gap-1.5 text-xs text-ink-soft">
                <input
                  type="checkbox"
                  checked={pretty}
                  onChange={(e) => setPretty(e.target.checked)}
                  className="accent-signal"
                />
                Pretty
              </label>
            )}
          </div>

          <div className="flex-1 overflow-y-auto p-3">
            {tab === "body" && (
              <div className="space-y-2">
                {(preview.truncated || response.truncated) && (
                  <div className="flex flex-wrap items-center justify-between gap-2 rounded-field border border-warn/30 bg-warn-soft px-3 py-2 text-xs text-warn">
                    <span>
                      Preview capped at 16 KiB ({formatBytes(preview.totalBytes)} total). Use Copy
                      or Download for the full response.
                    </span>
                  </div>
                )}
                <pre className="tabular max-h-[55vh] overflow-auto rounded-field border border-edge bg-sunken p-3 text-xs text-ink">
                  {preview.text || "(empty body)"}
                </pre>
              </div>
            )}

            {tab === "headers" && (
              <table className="w-full border-collapse text-left text-xs">
                <thead>
                  <tr className="border-b border-edge text-ink-faint">
                    <th className="py-1.5 pr-3 font-semibold">Header</th>
                    <th className="py-1.5 font-semibold">Value</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-edge">
                  {Object.entries(response.headers).map(([k, vals]) => (
                    <tr key={k}>
                      <td className="tabular py-1.5 pr-3 font-medium text-ink">{k}</td>
                      <td className="tabular break-all py-1.5 text-ink-soft">{vals.join(", ")}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            )}

            {tab === "timing" && (
              <dl className="tabular grid grid-cols-2 gap-2 text-xs">
                <div className="rounded-field border border-edge bg-sunken p-2.5">
                  <dt className="text-ink-faint">Total</dt>
                  <dd className="mt-0.5 text-sm font-semibold text-ink">
                    {response.timing.total_ms.toFixed(1)} ms
                  </dd>
                </div>
                <div className="rounded-field border border-edge bg-sunken p-2.5">
                  <dt className="text-ink-faint">TTFB</dt>
                  <dd className="mt-0.5 text-sm font-semibold text-ink">
                    {response.timing.ttfb_ms.toFixed(1)} ms
                  </dd>
                </div>
                <div className="rounded-field border border-edge bg-sunken p-2.5">
                  <dt className="text-ink-faint">DNS / TCP / TLS</dt>
                  <dd className="mt-0.5 text-ink">
                    {response.timing.dns_ms.toFixed(1)} / {response.timing.tcp_ms.toFixed(1)} /{" "}
                    {response.timing.tls_ms.toFixed(1)} ms
                  </dd>
                </div>
                <div className="rounded-field border border-edge bg-sunken p-2.5">
                  <dt className="text-ink-faint">Final URL</dt>
                  <dd className="mt-0.5 truncate text-ink" title={response.final_url}>
                    {response.final_url}
                  </dd>
                </div>
              </dl>
            )}
          </div>
        </>
      )}
    </section>
  );
}
