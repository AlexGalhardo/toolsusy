import { createDefaultDraft, type ApiRequestDraft, type KeyValue } from "./types";
import { isSensitiveHeader, redactDraft } from "./vars";

export type CurlShell = "posix" | "powershell";

export interface CurlFormatOptions {
  shell?: CurlShell;
  maskSecrets?: boolean;
  multiline?: boolean;
}

/** buildFinalUrl combines base URL, enabled query params, and query API key auth. */
export function buildFinalUrl(draft: ApiRequestDraft): string {
  const trimmed = draft.url.trim();
  if (!trimmed) return "";

  try {
    const parsed = new URL(trimmed);
    for (const q of draft.query_params) {
      if (!q.enabled || !q.key.trim()) continue;
      parsed.searchParams.append(q.key.trim(), q.value);
    }
    if (
      draft.auth.type === "apikey" &&
      draft.auth.api_key_in === "query" &&
      draft.auth.api_key_value
    ) {
      const name = draft.auth.api_key_name?.trim() || "api_key";
      parsed.searchParams.set(name, draft.auth.api_key_value);
    }
    return parsed.toString();
  } catch {
    return trimmed;
  }
}

function quotePosix(s: string): string {
  return `'${s.replace(/'/g, "'\\''")}'`;
}

function quotePowerShell(s: string): string {
  return `'${s.replace(/'/g, "''")}'`;
}

/** formatCurl renders an ApiRequestDraft as a POSIX or PowerShell cURL command. */
export function formatCurl(draft: ApiRequestDraft, opts: CurlFormatOptions = {}): string {
  const working = opts.maskSecrets ? redactDraft(draft) : draft;
  const shell = opts.shell ?? "posix";
  const quote = shell === "powershell" ? quotePowerShell : quotePosix;
  const cmd = shell === "powershell" ? "curl.exe" : "curl";
  const joiner = opts.multiline ? (shell === "powershell" ? " `\n  " : " \\\n  ") : " ";

  const parts: string[] = [cmd];
  let method = (working.method || "GET").toUpperCase();
  let bodyRaw = working.body.raw ?? "";
  let bodyMode = working.body.mode;
  let bodyContentType = working.body.content_type ?? "";

  if (working.protocol === "graphql") {
    method = "POST";
    bodyMode = "json";
    bodyContentType = "application/json";
    let variables: unknown;
    const rawVars = (working.graphql.variables ?? "").trim();
    if (rawVars) {
      try {
        variables = JSON.parse(rawVars);
      } catch {
        variables = undefined;
      }
    }
    bodyRaw = JSON.stringify({
      query: working.graphql.query,
      ...(working.graphql.operation_name?.trim()
        ? { operationName: working.graphql.operation_name.trim() }
        : {}),
      ...(variables !== undefined ? { variables } : {}),
    });
  } else if (working.protocol === "jsonrpc") {
    method = "POST";
    bodyMode = "json";
    bodyContentType = "application/json";
    if (working.jsonrpc.batch_mode && working.jsonrpc.batch_json?.trim()) {
      bodyRaw = working.jsonrpc.batch_json.trim();
    } else {
      let params: unknown;
      const rawParams = (working.jsonrpc.params ?? "").trim();
      if (rawParams) {
        try {
          params = JSON.parse(rawParams);
        } catch {
          params = undefined;
        }
      }
      bodyRaw = JSON.stringify({
        jsonrpc: working.jsonrpc.version || "2.0",
        method: working.jsonrpc.method,
        ...(params !== undefined ? { params } : {}),
        ...(working.jsonrpc.notification ? {} : { id: working.jsonrpc.id || "1" }),
      });
    }
  }

  if (method !== "GET") {
    parts.push(`-X ${method}`);
  }

  if (working.auth.type === "bearer" && working.auth.token) {
    parts.push(`-H ${quote(`Authorization: Bearer ${working.auth.token}`)}`);
  } else if (working.auth.type === "basic" && (working.auth.username || working.auth.password)) {
    parts.push(`-u ${quote(`${working.auth.username ?? ""}:${working.auth.password ?? ""}`)}`);
  } else if (
    working.auth.type === "apikey" &&
    (working.auth.api_key_in ?? "header") === "header" &&
    working.auth.api_key_value
  ) {
    const name = working.auth.api_key_name?.trim() || "X-API-Key";
    parts.push(`-H ${quote(`${name}: ${working.auth.api_key_value}`)}`);
  }

  let hasContentType = false;
  for (const h of working.headers) {
    if (!h.enabled || !h.key.trim()) continue;
    if (h.key.trim().toLowerCase() === "content-type") hasContentType = true;
    parts.push(`-H ${quote(`${h.key.trim()}: ${h.value}`)}`);
  }

  if (bodyMode === "json" || bodyMode === "text" || bodyMode === "raw") {
    if (!hasContentType) {
      const ct =
        bodyContentType ||
        (bodyMode === "json"
          ? "application/json"
          : bodyMode === "text"
            ? "text/plain"
            : "application/octet-stream");
      parts.push(`-H ${quote(`Content-Type: ${ct}`)}`);
    }
    if (bodyRaw) {
      parts.push(`--data-raw ${quote(bodyRaw)}`);
    }
  } else if (bodyMode === "form") {
    if (!hasContentType) {
      parts.push(`-H ${quote("Content-Type: application/x-www-form-urlencoded")}`);
    }
    for (const f of working.body.form ?? []) {
      if (!f.enabled || !f.key.trim()) continue;
      parts.push(`--data-urlencode ${quote(`${f.key}=${f.value}`)}`);
    }
  }

  const finalUrl = buildFinalUrl(working);
  if (finalUrl) {
    parts.push(quote(finalUrl));
  }

  return parts.join(joiner);
}

/** tokenizeCurl splits a POSIX or PowerShell cURL snippet respecting quotes and continuations. */
function tokenizeCurl(input: string): string[] {
  const normalized = input
    .replace(/\r\n/g, "\n")
    .replace(/\\\n/g, " ")
    .replace(/`\n/g, " ");

  const tokens: string[] = [];
  let cur = "";
  let inTok = false;
  let quote: "'" | '"' | null = null;

  for (let i = 0; i < normalized.length; i++) {
    const ch = normalized[i]!;

    if (quote) {
      if (quote === "'") {
        if (ch === "'") {
          quote = null;
        } else {
          cur += ch;
        }
        continue;
      }

      if (ch === "\\" && i + 1 < normalized.length) {
        const next = normalized[i + 1]!;
        if (next === '"' || next === "\\" || next === "$" || next === "`") {
          cur += next;
          i++;
          continue;
        }
      }
      if (ch === '"') {
        quote = null;
        continue;
      }
      cur += ch;
      continue;
    }

    if (/\s/.test(ch)) {
      if (inTok) {
        tokens.push(cur);
        cur = "";
        inTok = false;
      }
      continue;
    }

    if (ch === "'" || ch === '"') {
      quote = ch;
      inTok = true;
      continue;
    }

    if (ch === "\\" && i + 1 < normalized.length) {
      cur += normalized[++i]!;
      inTok = true;
      continue;
    }

    cur += ch;
    inTok = true;
  }

  if (quote) {
    throw new Error(`Unterminated ${quote} quote in cURL command.`);
  }
  if (inTok) tokens.push(cur);
  return tokens;
}

/** parseCurl parses a cURL command into an ApiRequestDraft. */
export function parseCurl(command: string): ApiRequestDraft {
  const tokens = tokenizeCurl(command.trim());
  if (tokens.length === 0) {
    throw new Error("Paste a cURL command to import.");
  }

  let idx = 0;
  const first = tokens[0]!.toLowerCase();
  if (first === "curl" || first === "curl.exe") {
    idx = 1;
  }

  const draft = createDefaultDraft();
  draft.headers = [];
  draft.query_params = [];
  draft.url = "";

  let explicitMethod = "";
  let rawUrl = "";
  const dataParts: string[] = [];

  const nextVal = (flag: string): string => {
    if (idx + 1 >= tokens.length) {
      throw new Error(`Flag ${flag} requires a value.`);
    }
    idx++;
    return tokens[idx]!;
  };

  for (; idx < tokens.length; idx++) {
    const tok = tokens[idx]!;
    let flag = tok;
    let inline = "";
    let hasEq = false;

    if (tok.startsWith("--") && tok.includes("=")) {
      const eq = tok.indexOf("=");
      flag = tok.slice(0, eq);
      inline = tok.slice(eq + 1);
      hasEq = true;
    }

    const val = (): string => (hasEq ? inline : nextVal(flag));

    switch (flag) {
      case "-X":
      case "--request":
        explicitMethod = val().trim().toUpperCase();
        break;
      case "-H":
      case "--header": {
        const hdr = val();
        const colon = hdr.indexOf(":");
        if (colon > 0) {
          const key = hdr.slice(0, colon).trim();
          const value = hdr.slice(colon + 1).trim();
          if (key.toLowerCase() === "authorization" && /^bearer\s+/i.test(value)) {
            draft.auth = { type: "bearer", token: value.replace(/^bearer\s+/i, "").trim() };
          } else {
            draft.headers.push({ key, value, enabled: true, secret: isSensitiveHeader(key) });
          }
        }
        break;
      }
      case "-u":
      case "--user": {
        const pair = val();
        const sep = pair.indexOf(":");
        draft.auth = {
          type: "basic",
          username: sep >= 0 ? pair.slice(0, sep) : pair,
          password: sep >= 0 ? pair.slice(sep + 1) : "",
        };
        break;
      }
      case "-d":
      case "--data":
      case "--data-raw":
      case "--data-binary":
      case "--data-ascii":
      case "--data-urlencode":
        dataParts.push(val());
        break;
      case "--url":
        rawUrl = val();
        break;
      case "-A":
      case "--user-agent":
        draft.headers.push({ key: "User-Agent", value: val(), enabled: true });
        break;
      case "-I":
      case "--head":
        explicitMethod = "HEAD";
        break;
      default:
        if (tok.startsWith("-X") && tok.length > 2) {
          explicitMethod = tok.slice(2).trim().toUpperCase();
        } else if (!tok.startsWith("-") && !rawUrl) {
          rawUrl = tok;
        }
    }
  }

  if (!rawUrl.trim()) {
    throw new Error("No URL found in cURL command.");
  }

  const normalizedUrl = rawUrl.includes("://") ? rawUrl : `https://${rawUrl}`;
  const parsed = new URL(normalizedUrl);
  const queryParams: KeyValue[] = [];
  parsed.searchParams.forEach((value, key) => {
    queryParams.push({ key, value, enabled: true });
  });
  parsed.search = "";

  draft.url = parsed.toString();
  draft.query_params = queryParams;

  if (dataParts.length > 0) {
    const joined = dataParts.join("&");
    const ct =
      draft.headers.find((h) => h.key.toLowerCase() === "content-type")?.value.toLowerCase() ?? "";

    if (ct.includes("application/x-www-form-urlencoded")) {
      const form: KeyValue[] = joined
        .split("&")
        .filter(Boolean)
        .map((pair) => {
          const eq = pair.indexOf("=");
          if (eq < 0) return { key: decodeURIComponent(pair), value: "", enabled: true };
          return {
            key: decodeURIComponent(pair.slice(0, eq)),
            value: decodeURIComponent(pair.slice(eq + 1)),
            enabled: true,
          };
        });
      draft.body = { mode: "form", raw: "", content_type: "application/x-www-form-urlencoded", form };
    } else if (ct.includes("json") || isValidJsonObjectOrArray(joined)) {
      draft.body = { mode: "json", raw: joined, content_type: "application/json", form: [] };
    } else {
      draft.body = { mode: "raw", raw: joined, content_type: ct || "text/plain", form: [] };
    }
  }

  draft.method = explicitMethod || (dataParts.length > 0 ? "POST" : "GET");
  draft.name = `${draft.method} ${parsed.pathname || "/"}`;

  return draft;
}

function isValidJsonObjectOrArray(text: string): boolean {
  const t = text.trim();
  if (!t.startsWith("{") && !t.startsWith("[")) return false;
  try {
    JSON.parse(t);
    return true;
  } catch {
    return false;
  }
}
