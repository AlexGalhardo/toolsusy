import type { ApiRequestDraft, StoredEnvVar } from "./types";

const validVarName = /^[A-Za-z0-9_.-]+$/;
const sensitiveHeaderNames = new Set([
  "authorization",
  "proxy-authorization",
  "cookie",
  "set-cookie",
  "x-api-key",
  "api-key",
  "x-auth-token",
]);

/** buildEnvMap flattens enabled variables into a key -> value lookup. */
export function buildEnvMap(vars: StoredEnvVar[]): Record<string, string> {
  const out: Record<string, string> = {};
  for (const v of vars) {
    if (!v.enabled) continue;
    const key = v.key.trim();
    if (!key) continue;
    // Skip masked server secrets whose plaintext value is not present in browser memory.
    if (v.secret && v.value === "") continue;
    out[key] = v.value;
  }
  return out;
}

/**
 * resolveString performs a deterministic single-pass substitution of
 * {{variable}} placeholders and returns sorted unique unresolved names.
 */
export function resolveString(
  input: string,
  vars: Record<string, string>,
): { value: string; unresolved: string[] } {
  if (!input.includes("{{")) {
    return { value: input, unresolved: [] };
  }

  let out = "";
  const missing = new Set<string>();
  let i = 0;

  while (i < input.length) {
    const open = input.indexOf("{{", i);
    if (open < 0) {
      out += input.slice(i);
      break;
    }

    out += input.slice(i, open);
    const close = input.indexOf("}}", open + 2);
    if (close < 0) {
      out += input.slice(open);
      break;
    }

    const name = input.slice(open + 2, close).trim();
    if (!validVarName.test(name)) {
      out += input.slice(open, close + 2);
      i = close + 2;
      continue;
    }

    if (Object.prototype.hasOwnProperty.call(vars, name)) {
      out += vars[name]!;
    } else {
      out += input.slice(open, close + 2);
      missing.add(name);
    }

    i = close + 2;
  }

  return { value: out, unresolved: Array.from(missing).sort() };
}

/**
 * resolveRequestDraft returns a resolved clone of draft without mutating the
 * input, plus sorted unique unresolved variable names.
 */
export function resolveRequestDraft(
  draft: ApiRequestDraft,
  vars: Record<string, string>,
): { request: ApiRequestDraft; unresolved: string[] } {
  const unresolvedSet = new Set<string>();

  const sub = (text: string | undefined): string => {
    if (!text) return text ?? "";
    const res = resolveString(text, vars);
    for (const m of res.unresolved) unresolvedSet.add(m);
    return res.value;
  };

  const resolved: ApiRequestDraft = {
    ...draft,
    url: sub(draft.url),
    headers: draft.headers.map((h) => ({ ...h, key: sub(h.key), value: sub(h.value) })),
    query_params: draft.query_params.map((q) => ({ ...q, key: sub(q.key), value: sub(q.value) })),
    auth: {
      ...draft.auth,
      token: sub(draft.auth.token),
      username: sub(draft.auth.username),
      password: sub(draft.auth.password),
      api_key_name: sub(draft.auth.api_key_name),
      api_key_value: sub(draft.auth.api_key_value),
    },
    body: {
      ...draft.body,
      raw: sub(draft.body.raw),
      content_type: sub(draft.body.content_type),
      form: (draft.body.form ?? []).map((f) => ({ ...f, key: sub(f.key), value: sub(f.value) })),
    },
    graphql: {
      query: sub(draft.graphql.query),
      operation_name: sub(draft.graphql.operation_name),
      variables: sub(draft.graphql.variables),
    },
    jsonrpc: {
      ...draft.jsonrpc,
      method: sub(draft.jsonrpc.method),
      params: sub(draft.jsonrpc.params),
      id: sub(draft.jsonrpc.id),
      batch_json: sub(draft.jsonrpc.batch_json),
    },
    subprotocols: (draft.subprotocols ?? []).map((s) => sub(s)),
  };

  return { request: resolved, unresolved: Array.from(unresolvedSet).sort() };
}

/** isSensitiveHeader reports whether a header name typically carries secrets. */
export function isSensitiveHeader(name: string): boolean {
  return sensitiveHeaderNames.has(name.trim().toLowerCase());
}

/** redactDraft returns a copy of draft with auth credentials and secret headers masked. */
export function redactDraft(draft: ApiRequestDraft, mask = "***"): ApiRequestDraft {
  return {
    ...draft,
    headers: draft.headers.map((h) =>
      (h.secret || isSensitiveHeader(h.key)) && h.value ? { ...h, value: mask } : { ...h },
    ),
    query_params: draft.query_params.map((q) =>
      q.secret && q.value ? { ...q, value: mask } : { ...q },
    ),
    auth: {
      ...draft.auth,
      token: draft.auth.token ? mask : "",
      password: draft.auth.password ? mask : "",
      api_key_value: draft.auth.api_key_value ? mask : "",
    },
    body: {
      ...draft.body,
      form: (draft.body.form ?? []).map((f) =>
        f.secret && f.value ? { ...f, value: mask } : { ...f },
      ),
    },
  };
}
