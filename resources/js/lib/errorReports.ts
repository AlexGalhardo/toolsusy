import { request } from "./conversions";

/** TelemetryReport mirrors apiv1.TelemetryReportView. */
export interface TelemetryReport {
  id: string;
  fingerprint: string;
  area: string;
  target?: string;
  title: string;
  message: string;
  app_version?: string;
  os: string;
  arch: string;
  context?: Record<string, string>;
  occurred_at: string;
  issue_url?: string;
  issue_number?: number;
  submitted_at?: string | null;
  markdown: string;
}

/** TelemetryState is returned by GET /api/v1/telemetry. Raw tokens are never included. */
export interface TelemetryState {
  enabled: boolean;
  has_token: boolean;
  recent: TelemetryReport[];
}

export interface BrowserErrorPayload {
  area?: string;
  target?: string;
  title?: string;
  message: string;
  stack?: string;
  url?: string;
  context?: Record<string, string>;
}

export interface SubmitReportResult {
  issue_number: number;
  issue_url: string;
  created: boolean;
  commented: boolean;
}

/** fetchTelemetry loads error-reporting status and sanitized recent reports. */
export function fetchTelemetry(): Promise<TelemetryState> {
  return request("/api/v1/telemetry");
}

/** setTelemetryEnabled persists the user's error-reporting toggle. */
export function setTelemetryEnabled(enabled: boolean): Promise<{ enabled: boolean; has_token: boolean }> {
  return request("/api/v1/telemetry/enabled", {
    method: "PUT",
    body: JSON.stringify({ enabled }),
  });
}

/** saveTelemetryToken stores an optional fine-grained GitHub PAT on the server. */
export function saveTelemetryToken(token: string): Promise<{ has_token: boolean }> {
  return request("/api/v1/telemetry/token", {
    method: "PUT",
    body: JSON.stringify({ token }),
  });
}

/** deleteTelemetryToken removes any stored GitHub PAT. */
export function deleteTelemetryToken(): Promise<{ has_token: boolean }> {
  return request("/api/v1/telemetry/token", { method: "DELETE" });
}

/** testTelemetryToken verifies repository read access without creating an issue. */
export function testTelemetryToken(): Promise<{ ok: boolean }> {
  return request("/api/v1/telemetry/token/test", { method: "POST" });
}

/** reportBrowserError sends a browser error to the server for sanitization and local ledger capture. */
export function reportBrowserError(
  payload: BrowserErrorPayload,
): Promise<{ recorded: boolean; report?: TelemetryReport }> {
  return request("/api/v1/telemetry/browser-error", {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

/** submitTelemetryReport submits a stored sanitized report to GitHub using the saved PAT. */
export function submitTelemetryReport(id: string): Promise<SubmitReportResult> {
  return request(`/api/v1/telemetry/reports/${encodeURIComponent(id)}/submit`, {
    method: "POST",
  });
}

/**
 * isSafeGitHubIssueURL validates that an issue link points strictly to
 * https://github.com/ (refusing javascript:, data:, http:, or other origins).
 */
export function isSafeGitHubIssueURL(raw: string | undefined | null): raw is string {
  if (!raw) return false;
  const trimmed = raw.trim();
  if (!trimmed) return false;

  try {
    const parsed = new URL(trimmed);
    return parsed.protocol === "https:" && parsed.hostname.toLowerCase() === "github.com";
  } catch {
    return false;
  }
}

/** formatFallbackMarkdown produces a clean sanitized Markdown report if server markdown is absent. */
export function formatFallbackMarkdown(report: TelemetryReport): string {
  if (report.markdown && report.markdown.trim() !== "") {
    return report.markdown;
  }

  const lines = [
    "## Summary",
    "",
    `- **Area**: \`${report.area || "web"}\``,
    ...(report.target ? [`- **Target**: \`${report.target}\``] : []),
    `- **App version**: \`${report.app_version || "dev"}\``,
    `- **OS/Arch**: \`${report.os || "unknown"}/${report.arch || "unknown"}\``,
    `- **Occurred at**: \`${report.occurred_at}\``,
    "",
    "## Error",
    "",
    "```text",
    report.message || "unexpected error",
    "```",
    "",
    `<!-- toolsusy-fp:${report.fingerprint} -->`,
  ];

  return `${lines.join("\n")}\n`;
}

const GITHUB_ISSUES_NEW_URL = "https://github.com/AlexGalhardo/toolsusy/issues/new";
const DEFAULT_ISSUE_LABEL = "auto-report";
/** Mirrors errorreport.MaxIssueURLLength on the Go side. */
const MAX_ISSUE_URL_CHARS = 6_000;

function areaFromPathname(pathname: string): string {
  const clean = pathname.trim().toLowerCase().replace(/^\/+|\/+$/g, "");
  if (!clean) return "home";
  const parts = clean.split("/");
  if (parts[0] === "tools" && parts[1]) return parts[1];
  return parts[0] || "web";
}

/** Strips tokens, URLs, emails, local paths and code-fence breaks before putting text in a GitHub URL. */
export function sanitizeToastMessage(raw: string): string {
  return raw
    .replace(/```/g, "'''")
    .replace(/\b(?:github_pat_|gh[pousr]_|vk_)[A-Za-z0-9_]+\b/g, "<token>")
    .replace(/https?:\/\/[^\s"'<>]+/gi, "<url>")
    .replace(/[A-Z0-9._%+-]+@[A-Z0-9.-]+\.[A-Z]{2,}/gi, "<email>")
    .replace(/\b(?:token|password|secret|key|sig|signature|sid|auth)=[^\s&"']+/gi, "$1=<redacted>")
    .replace(/\b(?:authorization|cookie|x-api-key)\s*:\s*[^\r\n]+/gi, "<redacted-header>")
    .replace(/(?:[A-Za-z]:\\|\/(?:Users|home|var|tmp|private|Volumes|mnt|storage|data)\/)[^\s"'<>]+/g, "<path>")
    .trim();
}

/**
 * buildToastIssueUrl builds a bounded-length, sanitized GitHub new-issue URL
 * for any error or warning toast/banner shown in the web UI.
 */
export function buildToastIssueUrl(
  kind: "error" | "warn",
  message: string,
  pathname = "/",
  occurredAt = new Date().toISOString().slice(0, 16).replace("T", " ") + " UTC",
): string {
  const area = areaFromPathname(pathname);
  const severity = kind === "warn" ? "warning" : "error";
  const clean = sanitizeToastMessage(message) || "unexpected error";
  const firstLine =
    clean
      .split(/\r?\n/)
      .map((line) => line.trim())
      .find(Boolean) ?? "unexpected error";
  const title = `[auto][web][${area}] ${firstLine.slice(0, 90)}`;
  const safePage = sanitizeToastMessage(pathname || "/") || "/";

  const buildWith = (maxChars: number): string => {
    const excerpt = clean.slice(0, maxChars);
    const body = [
      "## Summary",
      "",
      `- **Area**: \`${area}\``,
      "- **Target**: `web`",
      `- **Severity**: \`${severity}\``,
      `- **Page**: \`${safePage}\``,
      `- **Occurred at**: \`${occurredAt}\``,
      "",
      "## Error",
      "",
      "```text",
      excerpt,
      "```",
      "",
      "_Prepared from a Toolsusy error/warning banner; paths, URLs, emails and credentials are redacted._",
      "",
    ].join("\n");
    const params = new URLSearchParams({
      labels: DEFAULT_ISSUE_LABEL,
      title,
      body,
    });
    return `${GITHUB_ISSUES_NEW_URL}?${params.toString()}`;
  };

  for (const limit of [2_000, 600, 0]) {
    const candidate = buildWith(limit);
    if (candidate.length <= MAX_ISSUE_URL_CHARS || limit === 0) {
      return candidate;
    }
  }
  return buildWith(0);
}

let captureInstalled = false;

/**
 * installBrowserErrorCapture hooks window error and unhandledrejection events
 * once per page load, forwarding sanitized reports to /api/v1/telemetry/browser-error.
 */
export function installBrowserErrorCapture(): void {
  if (captureInstalled || typeof window === "undefined") {
    return;
  }
  captureInstalled = true;

  const seen = new Set<string>();
  const send = (message: string, stack?: string, target?: string): void => {
    const clean = message.trim();
    if (!clean) return;

    const key = `${target ?? ""}:${clean.slice(0, 120)}`;
    if (seen.has(key) || seen.size >= 10) return;
    seen.add(key);

    void reportBrowserError({
      area: "web",
      target: target || window.location.pathname,
      message: clean,
      stack,
      url: window.location.pathname,
    }).catch(() => {
      // Never cascade telemetry failures into user-visible errors.
    });
  };

  window.addEventListener("error", (event) => {
    const err = event.error instanceof Error ? event.error : undefined;
    send(err?.message || event.message || "Uncaught browser error", err?.stack, event.filename);
  });

  window.addEventListener("unhandledrejection", (event) => {
    const reason = event.reason;
    if (reason instanceof Error) {
      send(reason.message, reason.stack, "unhandledrejection");
    } else if (typeof reason === "string") {
      send(reason, undefined, "unhandledrejection");
    }
  });
}
