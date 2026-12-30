import { useEffect, useState } from "react";

import Icon from "./Icon";
import { ApiError } from "../lib/conversions";
import {
  deleteTelemetryToken,
  fetchTelemetry,
  formatFallbackMarkdown,
  isSafeGitHubIssueURL,
  saveTelemetryToken,
  setTelemetryEnabled,
  submitTelemetryReport,
  testTelemetryToken,
  type TelemetryReport,
  type TelemetryState,
} from "../lib/errorReports";
import { formatExactDateTime, formatRelativeTime } from "../lib/history";

/**
 * ErrorReportsCard lets the signed-in user toggle local privacy-safe error
 * reporting, inspect up to 5 recent sanitized errors, copy an agent-ready
 * Markdown report, open a pre-filled GitHub issue, or manage an optional
 * fine-grained GitHub PAT (stored encrypted on the server, never read back).
 */
export default function ErrorReportsCard(): React.ReactElement {
  const [state, setState] = useState<TelemetryState | null>(null);
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState(false);
  const [tokenInput, setTokenInput] = useState("");
  const [notice, setNotice] = useState<{ kind: "ok" | "bad"; text: string } | null>(null);
  const [copiedId, setCopiedId] = useState<string | null>(null);
  const [submittingId, setSubmittingId] = useState<string | null>(null);

  const load = async (): Promise<void> => {
    try {
      const data = await fetchTelemetry();
      setState(data);
    } catch {
      setState({ enabled: true, has_token: false, recent: [] });
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    void load();
  }, []);

  const flash = (kind: "ok" | "bad", text: string): void => {
    setNotice({ kind, text });
  };

  const onToggleEnabled = async (): Promise<void> => {
    if (!state || busy) return;
    setBusy(true);
    setNotice(null);

    try {
      const res = await setTelemetryEnabled(!state.enabled);
      setState({ ...state, enabled: res.enabled, has_token: res.has_token });
      flash("ok", res.enabled ? "Error reporting is now enabled." : "Error reporting is now paused.");
    } catch (err) {
      flash("bad", err instanceof ApiError ? err.message : "Could not update error reporting preference.");
    } finally {
      setBusy(false);
    }
  };

  const onSaveToken = async (e: React.FormEvent): Promise<void> => {
    e.preventDefault();
    if (!tokenInput.trim() || busy) return;
    setBusy(true);
    setNotice(null);

    try {
      const res = await saveTelemetryToken(tokenInput);
      setTokenInput("");
      setState((prev) => (prev ? { ...prev, has_token: res.has_token } : prev));
      flash("ok", "GitHub token saved. Only its presence is ever shown.");
    } catch (err) {
      flash("bad", err instanceof ApiError ? err.message : "Could not save GitHub token.");
    } finally {
      setBusy(false);
    }
  };

  const onTestToken = async (): Promise<void> => {
    if (busy) return;
    setBusy(true);
    setNotice(null);

    try {
      await testTelemetryToken();
      flash("ok", "GitHub token verified against repository access.");
    } catch (err) {
      flash("bad", err instanceof ApiError ? err.message : "GitHub token check failed.");
    } finally {
      setBusy(false);
    }
  };

  const onDeleteToken = async (): Promise<void> => {
    if (busy) return;
    setBusy(true);
    setNotice(null);

    try {
      await deleteTelemetryToken();
      setState((prev) => (prev ? { ...prev, has_token: false } : prev));
      flash("ok", "GitHub token removed.");
    } catch (err) {
      flash("bad", err instanceof ApiError ? err.message : "Could not remove GitHub token.");
    } finally {
      setBusy(false);
    }
  };

  const onCopyReport = async (rep: TelemetryReport): Promise<void> => {
    try {
      await navigator.clipboard.writeText(formatFallbackMarkdown(rep));
      setCopiedId(rep.id);
      window.setTimeout(() => setCopiedId((cur) => (cur === rep.id ? null : cur)), 2000);
    } catch {
      flash("bad", "Clipboard access was denied by the browser.");
    }
  };

  const onSubmitIssue = async (rep: TelemetryReport): Promise<void> => {
    if (submittingId) return;
    setSubmittingId(rep.id);
    setNotice(null);

    try {
      const res = await submitTelemetryReport(rep.id);
      setState((prev) => {
        if (!prev) return prev;
        return {
          ...prev,
          recent: prev.recent.map((item) =>
            item.id === rep.id
              ? { ...item, issue_number: res.issue_number, issue_url: res.issue_url }
              : item,
          ),
        };
      });
      flash(
        "ok",
        res.commented
          ? `Added occurrence comment to GitHub issue #${res.issue_number}.`
          : `Opened GitHub issue #${res.issue_number}.`,
      );
    } catch (err) {
      flash("bad", err instanceof ApiError ? err.message : "Could not submit report to GitHub.");
    } finally {
      setSubmittingId(null);
    }
  };

  const onCopyAllLogs = async (): Promise<void> => {
    const items = state?.recent ?? [];
    if (items.length === 0) {
      flash("bad", "No error logs available to copy.");
      return;
    }

    try {
      const combined = items.map((rep) => formatFallbackMarkdown(rep)).join("\n\n---\n\n");
      await navigator.clipboard.writeText(combined);
      flash("ok", "Copied all sanitized error logs to clipboard.");
    } catch {
      flash("bad", "Clipboard access was denied by the browser.");
    }
  };

  const recent = (state?.recent ?? []).slice(0, 5);

  return (
    <section className="mt-8 rounded-panel border border-edge bg-raised p-5">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="text-lg font-medium">Error reports</h2>
          <p className="mt-1 text-sm text-ink-soft">
            Captures unexpected failures locally with all API keys, tokens, emails, IPs, and user
            paths scrubbed before storage. Nothing leaves this instance unless you click to report.
          </p>
        </div>

        <label className="flex cursor-pointer items-center gap-2.5 text-sm font-medium text-ink">
          <input
            type="checkbox"
            checked={state?.enabled ?? true}
            disabled={loading || busy}
            onChange={() => void onToggleEnabled()}
            className="size-4 rounded-sm border-edge accent-signal"
          />
          <span>{state?.enabled === false ? "Paused" : "Capture errors"}</span>
        </label>
      </div>

      {notice && (
        <p
          role={notice.kind === "bad" ? "alert" : "status"}
          aria-live="polite"
          className={`mt-4 rounded-field border px-3 py-2 text-sm ${
            notice.kind === "ok"
              ? "border-ok/30 bg-ok-soft text-ok"
              : "border-bad/30 bg-bad-soft text-bad"
          }`}
        >
          {notice.text}
        </p>
      )}

      <div className="mt-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="label">Recent sanitized errors &amp; logs</p>
          <button
            type="button"
            disabled={recent.length === 0}
            onClick={() => void onCopyAllLogs()}
            className="inline-flex items-center gap-1.5 rounded-field border border-edge bg-surface px-2.5 py-1 text-xs font-medium text-ink transition-colors duration-100 hover:bg-sunken disabled:opacity-40"
          >
            <Icon name="copy" className="size-3.5" />
            Copy all error logs
          </button>
        </div>
        {loading ? (
          <p className="mt-2 text-sm text-ink-faint">Loading error ledger…</p>
        ) : recent.length === 0 ? (
          <p className="mt-2 rounded-field border border-edge bg-sunken px-3 py-3 text-sm text-ink-soft">
            No unexpected errors captured.
          </p>
        ) : (
          <ul className="mt-2 divide-y divide-edge rounded-field border border-edge bg-sunken">
            {recent.map((rep) => {
              const safeIssueUrl = isSafeGitHubIssueURL(rep.issue_url) ? rep.issue_url : null;
              const isSubmitted = Boolean(rep.issue_number && rep.issue_number > 0);

              return (
                <li key={rep.id} className="space-y-2 p-3">
                  <div className="flex flex-wrap items-baseline justify-between gap-2">
                    <div className="flex min-w-0 items-center gap-2">
                      <span className="rounded border border-edge bg-raised px-1.5 py-0.5 text-[0.6875rem] font-semibold uppercase tracking-[0.06em] text-ink-soft">
                        {rep.area}
                      </span>
                      <p className="truncate text-sm font-medium text-ink">{rep.title}</p>
                    </div>
                    <span className="tabular shrink-0 text-xs text-ink-faint">
                      {formatExactDateTime(rep.occurred_at)} · {formatRelativeTime(rep.occurred_at)}
                    </span>
                  </div>

                  <p className="tabular line-clamp-2 text-xs text-ink-soft">{rep.message}</p>

                  <div className="flex flex-wrap items-center gap-2 pt-1">
                    <button
                      type="button"
                      onClick={() => void onCopyReport(rep)}
                      className="inline-flex items-center gap-1.5 rounded-field border border-edge bg-raised px-2.5 py-1 text-xs font-medium text-ink transition-colors duration-100 hover:bg-surface"
                    >
                      <Icon name="copy" className="size-3.5" />
                      {copiedId === rep.id ? "Copied" : "Copy report"}
                    </button>

                    {safeIssueUrl && (
                      <a
                        href={safeIssueUrl}
                        target="_blank"
                        rel="noopener noreferrer"
                        className="inline-flex items-center gap-1.5 rounded-field border border-edge bg-raised px-2.5 py-1 text-xs font-medium text-signal transition-colors duration-100 hover:bg-surface"
                      >
                        <Icon name="external" className="size-3.5" />
                        {isSubmitted ? `View issue #${rep.issue_number}` : "Report on GitHub"}
                      </a>
                    )}

                    {state?.has_token && !isSubmitted && (
                      <button
                        type="button"
                        disabled={submittingId === rep.id}
                        onClick={() => void onSubmitIssue(rep)}
                        className="inline-flex items-center gap-1.5 rounded-field bg-signal px-2.5 py-1 text-xs font-medium text-raised transition-opacity duration-100 hover:opacity-90 disabled:opacity-50 dark:text-surface"
                      >
                        {submittingId === rep.id ? "Submitting…" : "Submit with token"}
                      </button>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </div>

      <div className="mt-6 border-t border-edge pt-4">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <p className="label">Optional GitHub token (auto-report issues)</p>
          <span
            className={`rounded-full border px-2 py-0.5 text-[0.6875rem] font-semibold uppercase tracking-[0.06em] ${
              state?.has_token
                ? "border-ok/30 bg-ok-soft text-ok"
                : "border-edge bg-sunken text-ink-faint"
            }`}
          >
            {state?.has_token ? "Token saved" : "Not configured"}
          </span>
        </div>
        <p className="mt-1 text-xs text-ink-soft">
          Optional fine-grained PAT with <code className="tabular">Issues: read and write</code> on{" "}
          <code className="tabular">AlexGalhardo/toolsusy</code>. Stored encrypted on disk and never
          returned to the browser.
        </p>

        <form onSubmit={(e) => void onSaveToken(e)} className="mt-3 flex flex-wrap items-center gap-2">
          <input
            type="password"
            value={tokenInput}
            onChange={(e) => setTokenInput(e.target.value)}
            placeholder={state?.has_token ? "Enter a new token to replace the saved one…" : "github_pat_…"}
            autoComplete="off"
            aria-label="Fine-grained GitHub personal access token"
            className="min-w-0 flex-1 rounded-field border border-edge bg-sunken px-3 py-2 text-sm text-ink placeholder:text-ink-faint focus:border-signal focus:outline-none"
          />
          <button
            type="submit"
            disabled={busy || !tokenInput.trim()}
            className="rounded-field bg-signal px-3.5 py-2 text-sm font-medium text-raised transition-opacity duration-100 hover:opacity-90 disabled:opacity-50 dark:text-surface"
          >
            Save
          </button>
          <button
            type="button"
            disabled={busy || !state?.has_token}
            onClick={() => void onTestToken()}
            className="rounded-field border border-edge px-3 py-2 text-sm font-medium text-ink transition-colors duration-100 hover:bg-sunken disabled:opacity-50"
          >
            Test
          </button>
          <button
            type="button"
            disabled={busy || !state?.has_token}
            onClick={() => void onDeleteToken()}
            className="rounded-field border border-edge px-3 py-2 text-sm font-medium text-ink transition-colors duration-100 hover:border-bad hover:text-bad disabled:opacity-50"
          >
            Remove
          </button>
        </form>
      </div>
    </section>
  );
}
