import { useMemo, useState } from "react";

import Icon from "../Icon";
import { formatCurl, type CurlShell } from "../../lib/apiclient/curl";
import { formatGraphQLTypeRef, mcpPresets } from "../../lib/apiclient/executor";
import type {
  ApiRequestDraft,
  AuthType,
  BodyMode,
  ExecutionMode,
  GraphQLSchema,
  KeyValue,
  Protocol,
  StoredCollection,
} from "../../lib/apiclient/types";

interface Props {
  draft: ApiRequestDraft;
  onChange: (next: ApiRequestDraft) => void;
  mode: ExecutionMode;
  onModeChange: (mode: ExecutionMode) => void;
  relayEnabled: boolean;
  sending: boolean;
  streamConnected: boolean;
  onSend: () => void;
  onCancel: () => void;
  onStreamSend: (message: string) => void;
  collections: StoredCollection[];
  onSaveRequest: (collectionId: string) => Promise<void>;
  schema: GraphQLSchema | null;
  schemaLoading: boolean;
  schemaError: string | null;
  onIntrospect: () => Promise<void>;
}

const protocols: { id: Protocol; label: string }[] = [
  { id: "rest", label: "REST" },
  { id: "graphql", label: "GraphQL" },
  { id: "jsonrpc", label: "JSON-RPC" },
  { id: "websocket", label: "WebSocket" },
  { id: "sse", label: "SSE" },
];

const httpMethods = ["GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"];

/**
 * RequestPane is the center pane of the 3-pane API Client Workbench:
 * protocol switcher, URL bar + Direct Browser / Server Relay mode toggle,
 * Send/Connect controls (Ctrl/Cmd+Enter), and tabbed editors.
 */
export default function RequestPane({
  draft,
  onChange,
  mode,
  onModeChange,
  relayEnabled,
  sending,
  streamConnected,
  onSend,
  onCancel,
  onStreamSend,
  collections,
  onSaveRequest,
  schema,
  schemaLoading,
  schemaError,
  onIntrospect,
}: Props): React.ReactElement {
  const [activeTab, setActiveTab] = useState<string>("params");
  const [curlShell, setCurlShell] = useState<CurlShell>("posix");
  const [maskCurlSecrets, setMaskCurlSecrets] = useState(true);
  const [curlCopied, setCurlCopied] = useState(false);
  const [wsMessage, setWsMessage] = useState('{"type":"ping"}');
  const [saveColId, setSaveColId] = useState("");
  const [saving, setSaving] = useState(false);

  const isStreaming = draft.protocol === "websocket" || draft.protocol === "sse";

  const tabs = useMemo(() => {
    switch (draft.protocol) {
      case "graphql":
        return [
          { id: "query", label: "Query" },
          { id: "headers", label: `Headers (${draft.headers.filter((h) => h.enabled && h.key).length})` },
          { id: "auth", label: "Auth" },
          { id: "schema", label: "Schema Explorer" },
          { id: "curl", label: "cURL" },
        ];
      case "jsonrpc":
        return [
          { id: "rpc", label: "Method & Params" },
          { id: "headers", label: `Headers (${draft.headers.filter((h) => h.enabled && h.key).length})` },
          { id: "auth", label: "Auth" },
          { id: "curl", label: "cURL" },
        ];
      case "websocket":
        return [
          { id: "ws", label: "Message" },
          { id: "params", label: "Query" },
        ];
      case "sse":
        return [{ id: "params", label: "Query" }];
      default:
        return [
          { id: "params", label: `Params (${draft.query_params.filter((q) => q.enabled && q.key).length})` },
          { id: "headers", label: `Headers (${draft.headers.filter((h) => h.enabled && h.key).length})` },
          { id: "auth", label: "Auth" },
          { id: "body", label: "Body" },
          { id: "curl", label: "cURL" },
        ];
    }
  }, [draft.protocol, draft.headers, draft.query_params]);

  const currentTab = tabs.some((t) => t.id === activeTab) ? activeTab : (tabs[0]?.id ?? "params");

  const generatedCurl = useMemo(
    () => formatCurl(draft, { shell: curlShell, maskSecrets: maskCurlSecrets, multiline: true }),
    [draft, curlShell, maskCurlSecrets],
  );

  const switchProtocol = (protocol: Protocol): void => {
    const next: ApiRequestDraft = { ...draft, protocol };
    if (protocol === "graphql" || protocol === "jsonrpc") {
      next.method = "POST";
    } else if (protocol === "websocket" && !draft.url.startsWith("ws")) {
      next.url = "wss://echo.websocket.events";
    } else if (protocol === "sse" && draft.url.startsWith("ws")) {
      next.url = "http://localhost:8080/events";
    }
    onChange(next);
  };

  const handleSave = async (): Promise<void> => {
    const targetCol = saveColId || draft.collection_id || collections[0]?.id;
    if (!targetCol) return;
    setSaving(true);
    try {
      await onSaveRequest(targetCol);
    } finally {
      setSaving(false);
    }
  };

  return (
    <section
      aria-label="Request builder"
      className="flex min-w-0 flex-col rounded-panel border border-edge bg-raised"
    >
      {/* Protocol switcher + Execution mode */}
      <div className="flex flex-wrap items-center justify-between gap-2 border-b border-edge px-3 py-2">
        <div role="tablist" aria-label="Protocol" className="inline-flex flex-wrap gap-1">
          {protocols.map((p) => (
            <button
              key={p.id}
              type="button"
              role="tab"
              aria-selected={draft.protocol === p.id}
              onClick={() => switchProtocol(p.id)}
              className={`rounded-field px-2.5 py-1 text-xs font-medium transition-colors duration-100 ${
                draft.protocol === p.id
                  ? "bg-signal text-raised dark:text-surface"
                  : "bg-sunken text-ink-soft hover:text-ink"
              }`}
            >
              {p.label}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2">
          {!isStreaming && (
            <div
              role="group"
              aria-label="Execution mode"
              className="inline-flex rounded-field border border-edge bg-sunken p-0.5 text-xs"
            >
              <button
                type="button"
                onClick={() => onModeChange("browser")}
                className={`rounded px-2 py-0.5 font-medium ${
                  mode === "browser" ? "bg-raised text-ink" : "text-ink-soft hover:text-ink"
                }`}
              >
                Direct Browser
              </button>
              <button
                type="button"
                disabled={!relayEnabled}
                onClick={() => onModeChange("relay")}
                title={
                  relayEnabled
                    ? "Execute via SSRF-hardened server relay"
                    : "Server relay is disabled on this server (APICLIENT_RELAY=off)"
                }
                className={`rounded px-2 py-0.5 font-medium disabled:cursor-not-allowed disabled:opacity-50 ${
                  mode === "relay" ? "bg-raised text-signal" : "text-ink-soft hover:text-ink"
                }`}
              >
                Server Relay
              </button>
            </div>
          )}
        </div>
      </div>

      {/* Request title + save */}
      <div className="flex flex-wrap items-center gap-2 border-b border-edge px-3 py-2">
        <input
          value={draft.name}
          onChange={(e) => onChange({ ...draft, name: e.target.value })}
          aria-label="Request name"
          placeholder="Request name"
          className="min-w-0 flex-1 bg-transparent text-sm font-medium text-ink placeholder:text-ink-faint focus:outline-none"
        />
        {collections.length > 0 && (
          <div className="flex items-center gap-1.5">
            <select
              value={saveColId || draft.collection_id || collections[0]?.id || ""}
              onChange={(e) => setSaveColId(e.target.value)}
              aria-label="Target collection"
              className="rounded-field border border-edge bg-sunken px-2 py-1 text-xs text-ink"
            >
              {collections.map((c) => (
                <option key={c.id} value={c.id}>
                  {c.name}
                </option>
              ))}
            </select>
            <button
              type="button"
              disabled={saving}
              onClick={() => void handleSave()}
              className="rounded-field border border-edge bg-sunken px-2.5 py-1 text-xs font-medium text-ink hover:bg-surface disabled:opacity-50"
            >
              {saving ? "Saving…" : "Save"}
            </button>
          </div>
        )}
      </div>

      {/* URL bar */}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          onSend();
        }}
        className="flex flex-wrap items-center gap-2 border-b border-edge p-3"
      >
        {draft.protocol === "rest" && (
          <select
            value={draft.method}
            onChange={(e) => onChange({ ...draft, method: e.target.value })}
            aria-label="HTTP method"
            className="tabular rounded-field border border-edge bg-sunken px-2.5 py-2 text-sm font-semibold text-ink focus:border-signal focus:outline-none"
          >
            {httpMethods.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        )}

        <input
          value={draft.url}
          onChange={(e) => onChange({ ...draft, url: e.target.value })}
          placeholder={
            draft.protocol === "websocket"
              ? "wss://echo.websocket.events"
              : "https://api.example.com/v1/resource or {{BASE_URL}}/path"
          }
          aria-label="Request URL"
          spellCheck={false}
          className="tabular min-w-0 flex-1 rounded-field border border-edge bg-sunken px-3 py-2 text-sm text-ink placeholder:text-ink-faint focus:border-signal focus:outline-none"
        />

        {sending || streamConnected ? (
          <button
            type="button"
            onClick={onCancel}
            className="inline-flex items-center gap-1.5 rounded-field border border-bad bg-bad-soft px-4 py-2 text-sm font-medium text-bad"
          >
            {isStreaming ? "Disconnect" : "Cancel"}
          </button>
        ) : (
          <button
            type="submit"
            className="inline-flex items-center gap-1.5 rounded-field bg-signal px-4 py-2 text-sm font-medium text-raised transition-opacity duration-100 hover:opacity-90 dark:text-surface"
          >
            <Icon name="send" className="size-4" />
            {isStreaming ? "Connect" : "Send"}
          </button>
        )}
      </form>

      {/* Sub-tabs */}
      <div className="flex flex-wrap gap-1 border-b border-edge px-3 py-1.5" role="tablist">
        {tabs.map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={currentTab === t.id}
            onClick={() => setActiveTab(t.id)}
            className={`rounded-field px-2.5 py-1 text-xs font-medium transition-colors duration-100 ${
              currentTab === t.id ? "bg-sunken text-ink" : "text-ink-soft hover:text-ink"
            }`}
          >
            {t.label}
          </button>
        ))}
        <span className="ml-auto self-center text-[0.6875rem] text-ink-faint">
          Ctrl/⌘+Enter to {isStreaming ? "connect" : "send"}
        </span>
      </div>

      {/* Tab panels */}
      <div className="flex-1 overflow-y-auto p-3">
        {currentTab === "params" && (
          <KeyValueEditor
            rows={draft.query_params}
            keyPlaceholder="param"
            valuePlaceholder="value or {{VAR}}"
            onChange={(query_params) => onChange({ ...draft, query_params })}
          />
        )}

        {currentTab === "headers" && (
          <KeyValueEditor
            rows={draft.headers}
            keyPlaceholder="Header-Name"
            valuePlaceholder="value or {{VAR}}"
            onChange={(headers) => onChange({ ...draft, headers })}
          />
        )}

        {currentTab === "auth" && (
          <div className="space-y-3">
            <label className="block">
              <span className="label">Authentication strategy</span>
              <select
                value={draft.auth.type}
                onChange={(e) =>
                  onChange({ ...draft, auth: { ...draft.auth, type: e.target.value as AuthType } })
                }
                className="input mt-1 max-w-xs"
              >
                <option value="none">None</option>
                <option value="bearer">Bearer Token</option>
                <option value="basic">Basic Auth</option>
                <option value="apikey">API Key</option>
              </select>
            </label>

            {draft.auth.type === "bearer" && (
              <label className="block">
                <span className="label">Bearer token</span>
                <input
                  type="password"
                  value={draft.auth.token ?? ""}
                  onChange={(e) =>
                    onChange({ ...draft, auth: { ...draft.auth, token: e.target.value } })
                  }
                  placeholder="{{API_TOKEN}} or paste token"
                  className="tabular input mt-1"
                />
              </label>
            )}

            {draft.auth.type === "basic" && (
              <div className="grid gap-3 sm:grid-cols-2">
                <label className="block">
                  <span className="label">Username</span>
                  <input
                    value={draft.auth.username ?? ""}
                    onChange={(e) =>
                      onChange({ ...draft, auth: { ...draft.auth, username: e.target.value } })
                    }
                    className="input mt-1"
                  />
                </label>
                <label className="block">
                  <span className="label">Password</span>
                  <input
                    type="password"
                    value={draft.auth.password ?? ""}
                    onChange={(e) =>
                      onChange({ ...draft, auth: { ...draft.auth, password: e.target.value } })
                    }
                    className="input mt-1"
                  />
                </label>
              </div>
            )}

            {draft.auth.type === "apikey" && (
              <div className="grid gap-3 sm:grid-cols-3">
                <label className="block">
                  <span className="label">Key name</span>
                  <input
                    value={draft.auth.api_key_name ?? "X-API-Key"}
                    onChange={(e) =>
                      onChange({ ...draft, auth: { ...draft.auth, api_key_name: e.target.value } })
                    }
                    className="tabular input mt-1"
                  />
                </label>
                <label className="block">
                  <span className="label">Key value</span>
                  <input
                    type="password"
                    value={draft.auth.api_key_value ?? ""}
                    onChange={(e) =>
                      onChange({ ...draft, auth: { ...draft.auth, api_key_value: e.target.value } })
                    }
                    className="tabular input mt-1"
                  />
                </label>
                <label className="block">
                  <span className="label">Add to</span>
                  <select
                    value={draft.auth.api_key_in ?? "header"}
                    onChange={(e) =>
                      onChange({
                        ...draft,
                        auth: {
                          ...draft.auth,
                          api_key_in: e.target.value as "header" | "query",
                        },
                      })
                    }
                    className="input mt-1"
                  >
                    <option value="header">Header</option>
                    <option value="query">Query param</option>
                  </select>
                </label>
              </div>
            )}
          </div>
        )}

        {currentTab === "body" && (
          <div className="space-y-3">
            <div className="flex flex-wrap gap-1.5">
              {(["none", "json", "text", "form", "raw"] as BodyMode[]).map((m) => (
                <button
                  key={m}
                  type="button"
                  onClick={() => onChange({ ...draft, body: { ...draft.body, mode: m } })}
                  className={`rounded-field border px-2.5 py-1 text-xs font-medium uppercase ${
                    draft.body.mode === m
                      ? "border-signal bg-signal-soft text-signal"
                      : "border-edge bg-sunken text-ink-soft hover:text-ink"
                  }`}
                >
                  {m}
                </button>
              ))}
            </div>

            {draft.body.mode === "form" && (
              <KeyValueEditor
                rows={draft.body.form ?? []}
                keyPlaceholder="field"
                valuePlaceholder="value"
                onChange={(form) => onChange({ ...draft, body: { ...draft.body, form } })}
              />
            )}

            {(draft.body.mode === "json" ||
              draft.body.mode === "text" ||
              draft.body.mode === "raw") && (
              <textarea
                rows={10}
                value={draft.body.raw ?? ""}
                onChange={(e) =>
                  onChange({ ...draft, body: { ...draft.body, raw: e.target.value } })
                }
                spellCheck={false}
                placeholder={
                  draft.body.mode === "json" ? '{\n  "key": "value"\n}' : "Request body payload…"
                }
                className="tabular block w-full rounded-field border border-edge bg-sunken p-3 text-xs text-ink focus:border-signal focus:outline-none"
              />
            )}
          </div>
        )}

        {currentTab === "query" && (
          <div className="space-y-3">
            <label className="block">
              <span className="label">GraphQL Query</span>
              <textarea
                rows={8}
                value={draft.graphql.query}
                onChange={(e) =>
                  onChange({ ...draft, graphql: { ...draft.graphql, query: e.target.value } })
                }
                spellCheck={false}
                className="tabular mt-1 block w-full rounded-field border border-edge bg-sunken p-3 text-xs text-ink focus:border-signal focus:outline-none"
              />
            </label>
            <div className="grid gap-3 sm:grid-cols-2">
              <label className="block">
                <span className="label">Operation name (optional)</span>
                <input
                  value={draft.graphql.operation_name ?? ""}
                  onChange={(e) =>
                    onChange({
                      ...draft,
                      graphql: { ...draft.graphql, operation_name: e.target.value },
                    })
                  }
                  className="tabular input mt-1"
                />
              </label>
              <label className="block">
                <span className="label">Variables (JSON object)</span>
                <textarea
                  rows={3}
                  value={draft.graphql.variables ?? "{}"}
                  onChange={(e) =>
                    onChange({
                      ...draft,
                      graphql: { ...draft.graphql, variables: e.target.value },
                    })
                  }
                  spellCheck={false}
                  className="tabular mt-1 block w-full rounded-field border border-edge bg-sunken p-2 text-xs text-ink focus:border-signal focus:outline-none"
                />
              </label>
            </div>
          </div>
        )}

        {currentTab === "schema" && (
          <div className="space-y-3">
            <div className="flex items-center justify-between gap-2">
              <p className="text-xs text-ink-soft">
                Run <code className="tabular">__schema</code> introspection to browse queries,
                mutations, and types.
              </p>
              <button
                type="button"
                disabled={schemaLoading}
                onClick={() => void onIntrospect()}
                className="rounded-field bg-signal px-3 py-1.5 text-xs font-medium text-raised disabled:opacity-50 dark:text-surface"
              >
                {schemaLoading ? "Introspecting…" : "Introspect schema"}
              </button>
            </div>

            {schemaError && (
              <p role="alert" className="rounded-field border border-bad/30 bg-bad-soft p-2.5 text-xs text-bad">
                {schemaError}
              </p>
            )}

            {schema && (
              <div className="space-y-3">
                {schema.queries && schema.queries.length > 0 && (
                  <div>
                    <p className="label">Queries ({schema.queries.length})</p>
                    <ul className="mt-1.5 divide-y divide-edge rounded-field border border-edge bg-sunken">
                      {schema.queries.slice(0, 30).map((f) => (
                        <li key={f.name} className="flex items-center justify-between gap-2 px-2.5 py-1.5 text-xs">
                          <span className="tabular font-medium text-ink">
                            {f.name}:{" "}
                            <span className="text-signal">{formatGraphQLTypeRef(f.type)}</span>
                          </span>
                          <button
                            type="button"
                            onClick={() => {
                              onChange({
                                ...draft,
                                graphql: {
                                  ...draft.graphql,
                                  query: `query {\n  ${f.name}\n}`,
                                },
                              });
                              setActiveTab("query");
                            }}
                            className="text-signal hover:underline"
                          >
                            Insert
                          </button>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}

                {schema.mutations && schema.mutations.length > 0 && (
                  <div>
                    <p className="label">Mutations ({schema.mutations.length})</p>
                    <ul className="mt-1.5 divide-y divide-edge rounded-field border border-edge bg-sunken">
                      {schema.mutations.slice(0, 20).map((f) => (
                        <li key={f.name} className="flex items-center justify-between gap-2 px-2.5 py-1.5 text-xs">
                          <span className="tabular font-medium text-ink">
                            {f.name}:{" "}
                            <span className="text-signal">{formatGraphQLTypeRef(f.type)}</span>
                          </span>
                          <button
                            type="button"
                            onClick={() => {
                              onChange({
                                ...draft,
                                graphql: {
                                  ...draft.graphql,
                                  query: `mutation {\n  ${f.name}\n}`,
                                },
                              });
                              setActiveTab("query");
                            }}
                            className="text-signal hover:underline"
                          >
                            Insert
                          </button>
                        </li>
                      ))}
                    </ul>
                  </div>
                )}
              </div>
            )}
          </div>
        )}

        {currentTab === "rpc" && (
          <div className="space-y-3">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="label mr-1">MCP presets:</span>
              {mcpPresets(draft.url || "http://localhost:8080/mcp").map((p) => (
                <button
                  key={p.name}
                  type="button"
                  onClick={() => onChange({ ...draft, jsonrpc: { ...p.jsonrpc } })}
                  className="rounded-field border border-edge bg-sunken px-2 py-1 text-xs text-ink-soft hover:text-ink"
                >
                  {p.jsonrpc.method}
                </button>
              ))}
              <label className="ml-auto flex items-center gap-1.5 text-xs text-ink-soft">
                <input
                  type="checkbox"
                  checked={Boolean(draft.jsonrpc.batch_mode)}
                  onChange={(e) =>
                    onChange({
                      ...draft,
                      jsonrpc: { ...draft.jsonrpc, batch_mode: e.target.checked },
                    })
                  }
                  className="accent-signal"
                />
                Batch JSON
              </label>
            </div>

            {draft.jsonrpc.batch_mode ? (
              <label className="block">
                <span className="label">Batch JSON-RPC 2.0 array</span>
                <textarea
                  rows={8}
                  value={draft.jsonrpc.batch_json ?? "[]"}
                  onChange={(e) =>
                    onChange({
                      ...draft,
                      jsonrpc: { ...draft.jsonrpc, batch_json: e.target.value },
                    })
                  }
                  spellCheck={false}
                  className="tabular mt-1 block w-full rounded-field border border-edge bg-sunken p-3 text-xs text-ink focus:border-signal focus:outline-none"
                />
              </label>
            ) : (
              <>
                <div className="grid gap-3 sm:grid-cols-3">
                  <label className="block sm:col-span-2">
                    <span className="label">Method</span>
                    <input
                      value={draft.jsonrpc.method}
                      onChange={(e) =>
                        onChange({
                          ...draft,
                          jsonrpc: { ...draft.jsonrpc, method: e.target.value },
                        })
                      }
                      placeholder="tools/list"
                      className="tabular input mt-1"
                    />
                  </label>
                  <label className="block">
                    <span className="label">Request ID</span>
                    <input
                      value={draft.jsonrpc.id ?? "1"}
                      disabled={Boolean(draft.jsonrpc.notification)}
                      onChange={(e) =>
                        onChange({ ...draft, jsonrpc: { ...draft.jsonrpc, id: e.target.value } })
                      }
                      className="tabular input mt-1"
                    />
                  </label>
                </div>

                <label className="flex items-center gap-2 text-xs text-ink-soft">
                  <input
                    type="checkbox"
                    checked={Boolean(draft.jsonrpc.notification)}
                    onChange={(e) =>
                      onChange({
                        ...draft,
                        jsonrpc: { ...draft.jsonrpc, notification: e.target.checked },
                      })
                    }
                    className="accent-signal"
                  />
                  Notification (omit id)
                </label>

                <label className="block">
                  <span className="label">Params (JSON object or array)</span>
                  <textarea
                    rows={6}
                    value={draft.jsonrpc.params ?? "{}"}
                    onChange={(e) =>
                      onChange({ ...draft, jsonrpc: { ...draft.jsonrpc, params: e.target.value } })
                    }
                    spellCheck={false}
                    className="tabular mt-1 block w-full rounded-field border border-edge bg-sunken p-3 text-xs text-ink focus:border-signal focus:outline-none"
                  />
                </label>
              </>
            )}
          </div>
        )}

        {currentTab === "ws" && (
          <div className="space-y-3">
            <label className="block">
              <span className="label">WebSocket message payload</span>
              <textarea
                rows={5}
                value={wsMessage}
                onChange={(e) => setWsMessage(e.target.value)}
                spellCheck={false}
                className="tabular mt-1 block w-full rounded-field border border-edge bg-sunken p-3 text-xs text-ink focus:border-signal focus:outline-none"
              />
            </label>
            <button
              type="button"
              disabled={!streamConnected || !wsMessage}
              onClick={() => onStreamSend(wsMessage)}
              className="rounded-field bg-signal px-3.5 py-1.5 text-xs font-medium text-raised disabled:opacity-50 dark:text-surface"
            >
              Send frame
            </button>
          </div>
        )}

        {currentTab === "curl" && (
          <div className="space-y-2.5">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <select
                  value={curlShell}
                  onChange={(e) => setCurlShell(e.target.value as CurlShell)}
                  aria-label="Shell syntax"
                  className="rounded-field border border-edge bg-sunken px-2 py-1 text-xs text-ink"
                >
                  <option value="posix">POSIX (bash / zsh)</option>
                  <option value="powershell">PowerShell (curl.exe)</option>
                </select>
                <label className="flex items-center gap-1.5 text-xs text-ink-soft">
                  <input
                    type="checkbox"
                    checked={maskCurlSecrets}
                    onChange={(e) => setMaskCurlSecrets(e.target.checked)}
                    className="accent-signal"
                  />
                  Mask secrets
                </label>
              </div>
              <button
                type="button"
                onClick={async () => {
                  try {
                    await navigator.clipboard.writeText(generatedCurl);
                    setCurlCopied(true);
                    window.setTimeout(() => setCurlCopied(false), 2000);
                  } catch {
                    // ignore
                  }
                }}
                className="inline-flex items-center gap-1 rounded-field border border-edge bg-sunken px-2.5 py-1 text-xs font-medium text-ink hover:bg-surface"
              >
                <Icon name="copy" className="size-3.5" />
                {curlCopied ? "Copied" : "Copy cURL"}
              </button>
            </div>
            <pre className="tabular overflow-x-auto rounded-field border border-edge bg-sunken p-3 text-xs text-ink">
              {generatedCurl}
            </pre>
          </div>
        )}
      </div>
    </section>
  );
}

function KeyValueEditor({
  rows,
  keyPlaceholder,
  valuePlaceholder,
  onChange,
}: {
  rows: KeyValue[];
  keyPlaceholder: string;
  valuePlaceholder: string;
  onChange: (rows: KeyValue[]) => void;
}): React.ReactElement {
  const update = (idx: number, patch: Partial<KeyValue>): void => {
    const next = [...rows];
    next[idx] = { ...next[idx]!, ...patch };
    onChange(next);
  };

  const remove = (idx: number): void => {
    onChange(rows.filter((_, i) => i !== idx));
  };

  return (
    <div className="space-y-2">
      {rows.map((row, idx) => (
        <div key={idx} className="flex items-center gap-1.5">
          <input
            type="checkbox"
            checked={row.enabled}
            onChange={(e) => update(idx, { enabled: e.target.checked })}
            aria-label={`Enable row ${idx + 1}`}
            className="size-4 accent-signal"
          />
          <input
            value={row.key}
            onChange={(e) => update(idx, { key: e.target.value })}
            placeholder={keyPlaceholder}
            className="tabular min-w-0 flex-1 rounded-field border border-edge bg-sunken px-2.5 py-1.5 text-xs text-ink placeholder:text-ink-faint focus:border-signal focus:outline-none"
          />
          <input
            value={row.value}
            onChange={(e) => update(idx, { value: e.target.value })}
            placeholder={valuePlaceholder}
            className="tabular min-w-0 flex-1 rounded-field border border-edge bg-sunken px-2.5 py-1.5 text-xs text-ink placeholder:text-ink-faint focus:border-signal focus:outline-none"
          />
          <button
            type="button"
            onClick={() => remove(idx)}
            aria-label={`Remove row ${idx + 1}`}
            className="p-1 text-ink-faint hover:text-bad"
          >
            <Icon name="close" className="size-3.5" />
          </button>
        </div>
      ))}
      <button
        type="button"
        onClick={() => onChange([...rows, { key: "", value: "", enabled: true }])}
        className="inline-flex items-center gap-1 text-xs font-medium text-signal hover:underline"
      >
        <Icon name="plus" className="size-3.5" />
        Add row
      </button>
    </div>
  );
}
