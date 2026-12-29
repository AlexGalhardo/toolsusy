import { request as apiFetch } from "../conversions";
import { buildFinalUrl } from "./curl";
import {
  createDefaultDraft,
  type ApiRequestDraft,
  type ApiResponseView,
  type ExecutionMode,
  type GraphQLSchema,
  type GraphQLType,
  type StoredEnvVar,
} from "./types";
import { buildEnvMap, resolveRequestDraft } from "./vars";

/** Max characters rendered inline in the response preview before prompting Copy/Download. */
export const RESPONSE_PREVIEW_LIMIT = 16 * 1024;

export interface PreviewSlice {
  text: string;
  truncated: boolean;
  totalBytes: number;
}

/** truncatePreview caps inline response rendering at limitBytes (16 KB default). */
export function truncatePreview(text: string, limitBytes: number = RESPONSE_PREVIEW_LIMIT): PreviewSlice {
  const totalBytes = new TextEncoder().encode(text).length;
  if (text.length <= limitBytes) {
    return { text, truncated: false, totalBytes };
  }
  return {
    text: text.slice(0, limitBytes),
    truncated: true,
    totalBytes,
  };
}

/** prettyPrintBody formats JSON bodies cleanly while passing non-JSON through untouched. */
export function prettyPrintBody(body: string, contentType: string): string {
  const trimmed = body.trim();
  if (!trimmed) return "";

  const looksJson =
    contentType.toLowerCase().includes("json") ||
    trimmed.startsWith("{") ||
    trimmed.startsWith("[");
  if (!looksJson) return body;

  try {
    return JSON.stringify(JSON.parse(trimmed), null, 2);
  } catch {
    return body;
  }
}

/** mcpPresets returns built-in MCP JSON-RPC 2.0 preset drafts. */
export function mcpPresets(endpoint = "http://localhost:8080/mcp"): ApiRequestDraft[] {
  const baseHeaders = [
    { key: "Accept", value: "application/json, text/event-stream", enabled: true },
    { key: "Content-Type", value: "application/json", enabled: true },
  ];

  const make = (name: string, method: string, params: string): ApiRequestDraft => ({
    ...createDefaultDraft(),
    name,
    protocol: "jsonrpc",
    method: "POST",
    url: endpoint,
    headers: baseHeaders.map((h) => ({ ...h })),
    jsonrpc: {
      version: "2.0",
      method,
      params,
      id: "1",
      notification: false,
      batch_mode: false,
      batch_json: "[]",
    },
  });

  return [
    make(
      "MCP: initialize",
      "initialize",
      JSON.stringify(
        {
          protocolVersion: "2024-11-05",
          capabilities: {},
          clientInfo: { name: "toolsusy-web", version: "0.13.0" },
        },
        null,
        2,
      ),
    ),
    make("MCP: tools/list", "tools/list", "{}"),
    make(
      "MCP: tools/call",
      "tools/call",
      JSON.stringify({ name: "example_tool", arguments: {} }, null, 2),
    ),
  ];
}

export const GRAPHQL_INTROSPECTION_QUERY = `query IntrospectionQuery {
  __schema {
    queryType { name }
    mutationType { name }
    subscriptionType { name }
    types {
      kind
      name
      description
      fields(includeDeprecated: true) {
        name
        description
        args {
          name
          description
          type { kind name ofType { kind name ofType { kind name ofType { kind name } } } }
          defaultValue
        }
        type { kind name ofType { kind name ofType { kind name ofType { kind name } } } }
        isDeprecated
      }
      inputFields {
        name
        description
        type { kind name ofType { kind name ofType { kind name } } }
        defaultValue
      }
    }
  }
}`;

/** formatGraphQLTypeRef renders a GraphQLTypeRef as SDL notation (e.g. "[String!]!"). */
export function formatGraphQLTypeRef(ref: { kind: string; name?: string; ofType?: unknown } | null | undefined): string {
  if (!ref) return "";
  if (ref.kind === "NON_NULL") {
    return `${formatGraphQLTypeRef(ref.ofType as typeof ref)}!`;
  }
  if (ref.kind === "LIST") {
    return `[${formatGraphQLTypeRef(ref.ofType as typeof ref)}]`;
  }
  return ref.name ?? "";
}

/** parseGraphQLIntrospection normalizes a raw GraphQL __schema payload. */
export function parseGraphQLIntrospection(payload: unknown): GraphQLSchema {
  const root = payload as {
    data?: { __schema?: RawSchema };
    __schema?: RawSchema;
  };
  const raw = root?.__schema ?? root?.data?.__schema;
  if (!raw) {
    throw new Error("Introspection response did not contain __schema.");
  }

  const queryType = raw.queryType?.name ?? "";
  const mutationType = raw.mutationType?.name ?? "";
  const subscriptionType = raw.subscriptionType?.name ?? "";

  const types: GraphQLType[] = [];
  let queries: GraphQLSchema["queries"] = [];
  let mutations: GraphQLSchema["mutations"] = [];
  let subscriptions: GraphQLSchema["subscriptions"] = [];

  for (const t of raw.types ?? []) {
    if (!t.name || t.name.startsWith("__")) continue;
    types.push(t);
    if (t.name === queryType) queries = t.fields ?? [];
    if (t.name === mutationType) mutations = t.fields ?? [];
    if (t.name === subscriptionType) subscriptions = t.fields ?? [];
  }

  types.sort((a, b) => a.name.localeCompare(b.name));

  return {
    query_type: queryType || undefined,
    mutation_type: mutationType || undefined,
    subscription_type: subscriptionType || undefined,
    queries,
    mutations,
    subscriptions,
    types,
  };
}

interface RawSchema {
  queryType?: { name: string } | null;
  mutationType?: { name: string } | null;
  subscriptionType?: { name: string } | null;
  types?: GraphQLType[];
}

function buildHeadersInit(draft: ApiRequestDraft, defaultContentType?: string): Headers {
  const headers = new Headers();
  let hasContentType = false;

  for (const h of draft.headers) {
    if (!h.enabled || !h.key.trim()) continue;
    if (h.key.trim().toLowerCase() === "content-type") hasContentType = true;
    headers.append(h.key.trim(), h.value);
  }

  if (!hasContentType && defaultContentType) {
    headers.set("Content-Type", defaultContentType);
  }

  if (draft.auth.type === "bearer" && draft.auth.token) {
    headers.set("Authorization", `Bearer ${draft.auth.token}`);
  } else if (draft.auth.type === "basic" && (draft.auth.username || draft.auth.password)) {
    const raw = `${draft.auth.username ?? ""}:${draft.auth.password ?? ""}`;
    headers.set("Authorization", `Basic ${btoa(raw)}`);
  } else if (
    draft.auth.type === "apikey" &&
    (draft.auth.api_key_in ?? "header") === "header" &&
    draft.auth.api_key_value
  ) {
    const name = draft.auth.api_key_name?.trim() || "X-API-Key";
    headers.set(name, draft.auth.api_key_value);
  }

  return headers;
}

function buildHttpPayload(draft: ApiRequestDraft): {
  method: string;
  body?: string;
  defaultContentType?: string;
} {
  if (draft.protocol === "graphql") {
    const query = draft.graphql.query.trim();
    if (!query) throw new Error("GraphQL query is required.");

    let variables: unknown;
    const rawVars = (draft.graphql.variables ?? "").trim();
    if (rawVars) {
      variables = JSON.parse(rawVars);
    }

    return {
      method: "POST",
      defaultContentType: "application/json",
      body: JSON.stringify({
        query,
        ...(draft.graphql.operation_name?.trim()
          ? { operationName: draft.graphql.operation_name.trim() }
          : {}),
        ...(variables !== undefined ? { variables } : {}),
      }),
    };
  }

  if (draft.protocol === "jsonrpc") {
    if (draft.jsonrpc.batch_mode) {
      const rawBatch = (draft.jsonrpc.batch_json ?? "").trim();
      JSON.parse(rawBatch);
      return {
        method: "POST",
        defaultContentType: "application/json",
        body: rawBatch,
      };
    }

    const method = draft.jsonrpc.method.trim();
    if (!method) throw new Error("JSON-RPC method is required.");

    let params: unknown;
    const rawParams = (draft.jsonrpc.params ?? "").trim();
    if (rawParams) {
      params = JSON.parse(rawParams);
    }

    return {
      method: "POST",
      defaultContentType: "application/json",
      body: JSON.stringify({
        jsonrpc: draft.jsonrpc.version || "2.0",
        method,
        ...(params !== undefined ? { params } : {}),
        ...(draft.jsonrpc.notification ? {} : { id: draft.jsonrpc.id || "1" }),
      }),
    };
  }

  const method = (draft.method || "GET").toUpperCase();
  if (method === "GET" || method === "HEAD" || draft.body.mode === "none") {
    return { method };
  }

  if (draft.body.mode === "form") {
    const params = new URLSearchParams();
    for (const f of draft.body.form ?? []) {
      if (!f.enabled || !f.key.trim()) continue;
      params.append(f.key.trim(), f.value);
    }
    return {
      method,
      defaultContentType: "application/x-www-form-urlencoded",
      body: params.toString(),
    };
  }

  const ct =
    draft.body.content_type?.trim() ||
    (draft.body.mode === "json"
      ? "application/json"
      : draft.body.mode === "text"
        ? "text/plain; charset=utf-8"
        : "application/octet-stream");

  return {
    method,
    defaultContentType: ct,
    body: draft.body.raw ?? "",
  };
}

/** executeRequest runs a REST, GraphQL, or JSON-RPC request in Direct Browser or Server Relay mode. */
export async function executeRequest(
  draft: ApiRequestDraft,
  opts: {
    mode: ExecutionMode;
    envVars: StoredEnvVar[];
    useActiveEnv?: boolean;
    signal?: AbortSignal;
  },
): Promise<ApiResponseView> {
  if (opts.mode === "relay") {
    return executeViaRelay(draft, opts.useActiveEnv ?? true, opts.signal);
  }

  const envMap = buildEnvMap(opts.envVars);
  const { request: resolved, unresolved } = resolveRequestDraft(draft, envMap);
  const finalUrl = buildFinalUrl(resolved);
  if (!finalUrl) {
    throw new Error("Request URL is required.");
  }

  const { method, body, defaultContentType } = buildHttpPayload(resolved);
  const headers = buildHeadersInit(resolved, defaultContentType);
  const started = performance.now();

  let response: Response;
  try {
    response = await fetch(finalUrl, {
      method,
      headers,
      body,
      signal: opts.signal,
    });
  } catch (err) {
    if (err instanceof DOMException && err.name === "AbortError") {
      throw new Error("Request cancelled.");
    }
    throw new Error(
      "Direct browser request failed (CORS, CSP, or network error). Enable CORS on the target or switch to Server Relay if enabled.",
    );
  }

  const ttfb = performance.now() - started;
  const text = await response.text();
  const total = performance.now() - started;

  const responseHeaders: Record<string, string[]> = {};
  response.headers.forEach((v, k) => {
    responseHeaders[k] = [v];
  });

  const sizeBytes = new TextEncoder().encode(text).length;

  return {
    status_code: response.status,
    status: `${response.status} ${response.statusText}`.trim(),
    headers: responseHeaders,
    body: text,
    content_type: response.headers.get("content-type") ?? "",
    size_bytes: sizeBytes,
    truncated: false,
    final_url: response.url || finalUrl,
    redirect_count: response.redirected ? 1 : 0,
    timing: {
      dns_ms: 0,
      tcp_ms: 0,
      tls_ms: 0,
      ttfb_ms: Math.round(ttfb * 10) / 10,
      total_ms: Math.round(total * 10) / 10,
    },
    mode: "browser",
    unresolved_vars: unresolved.length > 0 ? unresolved : undefined,
  };
}

async function executeViaRelay(
  draft: ApiRequestDraft,
  useActiveEnv: boolean,
  signal?: AbortSignal,
): Promise<ApiResponseView> {
  const payload = toRelayRequestPayload(draft);
  const data = await apiFetch<Omit<ApiResponseView, "mode">>("/api/v1/apiclient/send", {
    method: "POST",
    body: JSON.stringify({ request: payload, use_active_env: useActiveEnv }),
    signal,
  });

  return { ...data, mode: "relay" };
}

function toRelayRequestPayload(draft: ApiRequestDraft): Record<string, unknown> {
  const base: Record<string, unknown> = {
    protocol: draft.protocol,
    method: draft.method,
    url: draft.url,
    headers: draft.headers,
    query_params: draft.query_params,
    auth: draft.auth,
    body: draft.body,
  };

  if (draft.protocol === "graphql") {
    base.graphql = draft.graphql;
  }

  if (draft.protocol === "jsonrpc") {
    if (draft.jsonrpc.batch_mode && draft.jsonrpc.batch_json?.trim()) {
      const parsed = JSON.parse(draft.jsonrpc.batch_json) as unknown[];
      base.jsonrpc = {
        version: draft.jsonrpc.version || "2.0",
        batch: parsed,
      };
    } else {
      base.jsonrpc = {
        version: draft.jsonrpc.version || "2.0",
        method: draft.jsonrpc.method,
        params: draft.jsonrpc.params,
        id: draft.jsonrpc.id,
        notification: draft.jsonrpc.notification,
      };
    }
  }

  return base;
}

/** introspectGraphQL fetches and parses a GraphQL schema in either browser or relay mode. */
export async function introspectGraphQL(
  draft: ApiRequestDraft,
  opts: { mode: ExecutionMode; envVars: StoredEnvVar[]; useActiveEnv?: boolean },
): Promise<GraphQLSchema> {
  if (opts.mode === "relay") {
    const res = await apiFetch<{ schema: GraphQLSchema }>("/api/v1/apiclient/graphql/introspect", {
      method: "POST",
      body: JSON.stringify({
        url: draft.url,
        headers: draft.headers,
        auth: draft.auth,
        use_active_env: opts.useActiveEnv ?? true,
      }),
    });
    return res.schema;
  }

  const introspectDraft: ApiRequestDraft = {
    ...draft,
    protocol: "graphql",
    method: "POST",
    graphql: {
      query: GRAPHQL_INTROSPECTION_QUERY,
      operation_name: "IntrospectionQuery",
      variables: "",
    },
  };

  const resp = await executeRequest(introspectDraft, {
    mode: "browser",
    envVars: opts.envVars,
  });

  if (resp.status_code < 200 || resp.status_code >= 300) {
    throw new Error(`GraphQL introspection failed with HTTP ${resp.status_code}.`);
  }

  return parseGraphQLIntrospection(JSON.parse(resp.body));
}
