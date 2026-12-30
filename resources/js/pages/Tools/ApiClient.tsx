import { Head } from "@inertiajs/react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import GoBackButton from "../../components/GoBackButton";
import RequestPane from "../../components/apiclient/RequestPane";
import ResponsePane from "../../components/apiclient/ResponsePane";
import SidebarPane from "../../components/apiclient/SidebarPane";
import { executeRequest, introspectGraphQL } from "../../lib/apiclient/executor";
import {
  clearHistory,
  createCollection,
  deleteCollection,
  deleteEnvironment,
  deleteRequest,
  listCollections,
  listEnvironments,
  listHistory,
  listRequests,
  recordBrowserHistory,
  saveEnvironment,
  saveRequest,
  setActiveEnvironment,
} from "../../lib/apiclient/storeApi";
import {
  createDefaultDraft,
  type ApiRequestDraft,
  type ApiResponseView,
  type ExecutionMode,
  type GraphQLSchema,
  type StoredCollection,
  type StoredEnvVar,
  type StoredEnvironment,
  type StoredHistoryEntry,
  type StoredRequest,
  type StreamEventItem,
} from "../../lib/apiclient/types";
import { buildEnvMap, redactDraft, resolveRequestDraft } from "../../lib/apiclient/vars";
import { ApiError } from "../../lib/conversions";

interface Props {
  tool?: { name: string; title: string; summary: string };
  relayEnabled?: boolean;
}

/**
 * ApiClient is the minimalist 3-pane Web API Client Workbench (Plan 018):
 * Direct Browser execution by default (localhost/CORS) with optional
 * SSRF-hardened Server Relay when enabled, encrypted Collections & Environments,
 * GraphQL Schema Explorer, JSON-RPC 2.0 + MCP presets, WebSocket, and SSE.
 */
export default function ApiClient({ tool, relayEnabled = false }: Props): React.ReactElement {
  const [draft, setDraft] = useState<ApiRequestDraft>(createDefaultDraft);
  const [mode, setMode] = useState<ExecutionMode>("browser");
  const [sending, setSending] = useState(false);
  const [response, setResponse] = useState<ApiResponseView | null>(null);
  const [error, setError] = useState<string | null>(null);

  const [collections, setCollections] = useState<StoredCollection[]>([]);
  const [requests, setRequests] = useState<StoredRequest[]>([]);
  const [environments, setEnvironments] = useState<StoredEnvironment[]>([]);
  const [history, setHistory] = useState<StoredHistoryEntry[]>([]);

  const [schema, setSchema] = useState<GraphQLSchema | null>(null);
  const [schemaLoading, setSchemaLoading] = useState(false);
  const [schemaError, setSchemaError] = useState<string | null>(null);

  const [streamConnected, setStreamConnected] = useState(false);
  const [streamEvents, setStreamEvents] = useState<StreamEventItem[]>([]);

  const abortRef = useRef<AbortController | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const sseRef = useRef<EventSource | null>(null);

  const activeEnv = useMemo(
    () => environments.find((e) => e.is_active) ?? null,
    [environments],
  );

  const refreshStore = useCallback(async (): Promise<void> => {
    try {
      const [cols, reqs, envs, hist] = await Promise.all([
        listCollections(),
        listRequests(),
        listEnvironments(),
        listHistory(50),
      ]);
      setCollections(cols.data ?? []);
      setRequests(reqs.data ?? []);
      setEnvironments(envs.data ?? []);
      setHistory(hist.data ?? []);
    } catch {
      // Keep workbench usable even if initial persistence fetch fails.
    }
  }, []);

  useEffect(() => {
    void refreshStore();
    return () => {
      abortRef.current?.abort();
      wsRef.current?.close();
      sseRef.current?.close();
    };
  }, [refreshStore]);

  const appendStreamEvent = useCallback(
    (direction: StreamEventItem["direction"], data: string, event?: string): void => {
      setStreamEvents((prev) => [
        ...prev.slice(-499),
        {
          id: `${Date.now()}-${Math.random().toString(36).slice(2, 8)}`,
          direction,
          event,
          data,
          timestamp: new Date().toLocaleTimeString("en", { hour12: false }),
        },
      ]);
    },
    [],
  );

  const disconnectStream = useCallback((): void => {
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }
    if (sseRef.current) {
      sseRef.current.close();
      sseRef.current = null;
    }
    setStreamConnected(false);
  }, []);

  const handleCancel = useCallback((): void => {
    abortRef.current?.abort();
    abortRef.current = null;
    setSending(false);
    disconnectStream();
  }, [disconnectStream]);

  const handleSend = useCallback(async (): Promise<void> => {
    setError(null);

    if (draft.protocol === "websocket") {
      disconnectStream();
      const envMap = buildEnvMap(activeEnv?.vars ?? []);
      const { request: resolved } = resolveRequestDraft(draft, envMap);
      try {
        const ws = new WebSocket(resolved.url, resolved.subprotocols?.filter(Boolean));
        wsRef.current = ws;
        appendStreamEvent("system", `Connecting to ${resolved.url}…`);
        ws.onopen = () => {
          setStreamConnected(true);
          appendStreamEvent("system", "WebSocket connected.");
        };
        ws.onmessage = (ev) => {
          appendStreamEvent("in", typeof ev.data === "string" ? ev.data : String(ev.data));
        };
        ws.onerror = () => {
          setError("WebSocket connection error.");
        };
        ws.onclose = (ev) => {
          setStreamConnected(false);
          appendStreamEvent("system", `Closed (code ${ev.code}).`);
        };
      } catch (err) {
        setError(err instanceof Error ? err.message : "Could not open WebSocket.");
      }
      return;
    }

    if (draft.protocol === "sse") {
      disconnectStream();
      const envMap = buildEnvMap(activeEnv?.vars ?? []);
      const { request: resolved } = resolveRequestDraft(draft, envMap);
      try {
        const es = new EventSource(resolved.url);
        sseRef.current = es;
        appendStreamEvent("system", `Subscribing to ${resolved.url}…`);
        es.onopen = () => {
          setStreamConnected(true);
          appendStreamEvent("system", "SSE stream open.");
        };
        es.onmessage = (ev) => {
          appendStreamEvent("in", ev.data, "message");
        };
        es.onerror = () => {
          setError("SSE stream error or closed by server.");
          if (es.readyState === EventSource.CLOSED) {
            setStreamConnected(false);
          }
        };
      } catch (err) {
        setError(err instanceof Error ? err.message : "Could not open EventSource.");
      }
      return;
    }

    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    setSending(true);

    try {
      const res = await executeRequest(draft, {
        mode,
        envVars: activeEnv?.vars ?? [],
        useActiveEnv: Boolean(activeEnv),
        signal: controller.signal,
      });
      setResponse(res);

      if (mode === "browser") {
        void recordBrowserHistory({
          protocol: draft.protocol,
          method: draft.method,
          url: res.final_url,
          status_code: res.status_code,
          duration_ms: Math.round(res.timing.total_ms),
          bytes_out: res.size_bytes,
          request_snapshot: redactDraft(draft),
        })
          .then(() => listHistory(50))
          .then((h) => setHistory(h.data ?? []))
          .catch(() => {
            // History recording failure should never block viewing the response.
          });
      } else {
        void listHistory(50)
          .then((h) => setHistory(h.data ?? []))
          .catch(() => undefined);
      }
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message);
      } else if (err instanceof Error) {
        setError(err.message);
      } else {
        setError("Request failed.");
      }
    } finally {
      setSending(false);
    }
  }, [draft, mode, activeEnv, appendStreamEvent, disconnectStream]);

  // Ctrl/Cmd+Enter keyboard shortcut to send/connect.
  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent): void => {
      if ((event.ctrlKey || event.metaKey) && event.key === "Enter") {
        event.preventDefault();
        void handleSend();
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [handleSend]);

  const handleStreamSend = (message: string): void => {
    if (!wsRef.current || wsRef.current.readyState !== WebSocket.OPEN) return;
    wsRef.current.send(message);
    appendStreamEvent("out", message);
  };

  const handleIntrospect = async (): Promise<void> => {
    setSchemaLoading(true);
    setSchemaError(null);
    try {
      const result = await introspectGraphQL(draft, {
        mode,
        envVars: activeEnv?.vars ?? [],
        useActiveEnv: Boolean(activeEnv),
      });
      setSchema(result);
    } catch (err) {
      setSchemaError(err instanceof Error ? err.message : "GraphQL introspection failed.");
    } finally {
      setSchemaLoading(false);
    }
  };

  const handleSelectStoredRequest = (stored: StoredRequest): void => {
    const base = createDefaultDraft();
    setDraft({
      ...base,
      ...(stored.config ?? {}),
      id: stored.id,
      collection_id: stored.collection_id,
      name: stored.name,
      protocol: stored.protocol || "rest",
      method: stored.method || "GET",
      url: stored.url || "",
      headers: stored.config?.headers ?? base.headers,
      query_params: stored.config?.query_params ?? base.query_params,
      auth: stored.config?.auth ?? base.auth,
      body: stored.config?.body ?? base.body,
      graphql: stored.config?.graphql ?? base.graphql,
      jsonrpc: stored.config?.jsonrpc ?? base.jsonrpc,
    });
    setResponse(null);
    setError(null);
  };

  const handleLoadHistory = (entry: StoredHistoryEntry): void => {
    const base = createDefaultDraft();
    setDraft({
      ...base,
      ...(entry.request_snapshot ?? {}),
      name: `${entry.method || entry.protocol.toUpperCase()} ${entry.url}`,
      protocol: entry.protocol || "rest",
      method: entry.method || "GET",
      url: entry.url,
    });
  };

  return (
    <>
      <Head title={tool?.title ?? "API Client Workbench"} />

      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <div className="flex items-start gap-3">
          <GoBackButton />
          <div>
            <h1 className="text-3xl font-semibold tracking-tight">
              {tool?.title ?? "API Client Workbench"}
            </h1>
            <p className="mt-1 text-sm text-ink-soft">
              {tool?.summary ??
                "REST, GraphQL, JSON-RPC 2.0 (MCP), WebSocket, and SSE in your browser."}
            </p>
          </div>
        </div>
        {activeEnv && (
          <span className="rounded-full border border-signal/30 bg-signal-soft px-2.5 py-0.5 text-xs font-medium text-signal">
            Env: {activeEnv.name}
          </span>
        )}
      </div>

      <div className="mt-6 grid min-h-[70vh] gap-4 lg:grid-cols-[15rem_minmax(0,1fr)_minmax(0,1fr)]">
        <SidebarPane
          collections={collections}
          requests={requests}
          environments={environments}
          history={history}
          activeEnvId={activeEnv?.id ?? ""}
          onSelectRequest={handleSelectStoredRequest}
          onSelectDraft={(next) => {
            setDraft(next);
            setResponse(null);
            setError(null);
          }}
          onCreateCollection={async (name) => {
            const created = await createCollection(name);
            setCollections((prev) => [...prev, created]);
          }}
          onDeleteCollection={async (id) => {
            await deleteCollection(id);
            setCollections((prev) => prev.filter((c) => c.id !== id));
            setRequests((prev) => prev.filter((r) => r.collection_id !== id));
          }}
          onDeleteRequest={async (id) => {
            await deleteRequest(id);
            setRequests((prev) => prev.filter((r) => r.id !== id));
          }}
          onSaveEnvironment={async (input: {
            id?: string;
            name: string;
            is_active: boolean;
            vars: StoredEnvVar[];
          }) => {
            await saveEnvironment(input);
            const envs = await listEnvironments();
            setEnvironments(envs.data ?? []);
          }}
          onActivateEnvironment={async (id) => {
            await setActiveEnvironment(id);
            const envs = await listEnvironments();
            setEnvironments(envs.data ?? []);
          }}
          onDeleteEnvironment={async (id) => {
            await deleteEnvironment(id);
            setEnvironments((prev) => prev.filter((e) => e.id !== id));
          }}
          onClearHistory={async () => {
            await clearHistory();
            setHistory([]);
          }}
          onLoadHistory={handleLoadHistory}
        />

        <RequestPane
          draft={draft}
          onChange={setDraft}
          mode={mode}
          onModeChange={setMode}
          relayEnabled={relayEnabled}
          sending={sending}
          streamConnected={streamConnected}
          onSend={() => void handleSend()}
          onCancel={handleCancel}
          onStreamSend={handleStreamSend}
          collections={collections}
          onSaveRequest={async (collectionId) => {
            const saved = await saveRequest(draft, collectionId);
            setDraft((prev) => ({ ...prev, id: saved.id, collection_id: saved.collection_id }));
            const reqs = await listRequests();
            setRequests(reqs.data ?? []);
          }}
          schema={schema}
          schemaLoading={schemaLoading}
          schemaError={schemaError}
          onIntrospect={handleIntrospect}
        />

        <ResponsePane
          protocol={draft.protocol}
          response={response}
          error={error}
          sending={sending}
          streamConnected={streamConnected}
          streamEvents={streamEvents}
          onClearStream={() => setStreamEvents([])}
        />
      </div>
    </>
  );
}
