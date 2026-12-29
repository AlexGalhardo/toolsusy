import { useState } from "react";

import Icon from "../Icon";
import { parseCurl } from "../../lib/apiclient/curl";
import { mcpPresets } from "../../lib/apiclient/executor";
import type {
  ApiRequestDraft,
  StoredCollection,
  StoredEnvVar,
  StoredEnvironment,
  StoredHistoryEntry,
  StoredRequest,
} from "../../lib/apiclient/types";
import { formatRelativeTime } from "../../lib/history";

type PaneTab = "collections" | "environments" | "history";

interface Props {
  collections: StoredCollection[];
  requests: StoredRequest[];
  environments: StoredEnvironment[];
  history: StoredHistoryEntry[];
  activeEnvId: string;
  onSelectRequest: (req: StoredRequest) => void;
  onSelectDraft: (draft: ApiRequestDraft) => void;
  onCreateCollection: (name: string) => Promise<void>;
  onDeleteCollection: (id: string) => Promise<void>;
  onDeleteRequest: (id: string) => Promise<void>;
  onSaveEnvironment: (input: {
    id?: string;
    name: string;
    is_active: boolean;
    vars: StoredEnvVar[];
  }) => Promise<void>;
  onActivateEnvironment: (id: string) => Promise<void>;
  onDeleteEnvironment: (id: string) => Promise<void>;
  onClearHistory: () => Promise<void>;
  onLoadHistory: (entry: StoredHistoryEntry) => void;
}

/**
 * SidebarPane is the left pane of the 3-pane API Client Workbench:
 * Collections + Saved Requests, Environments ({{var}} manager with masked
 * secrets), Execution History, cURL importer, and MCP presets.
 */
export default function SidebarPane({
  collections,
  requests,
  environments,
  history,
  activeEnvId,
  onSelectRequest,
  onSelectDraft,
  onCreateCollection,
  onDeleteCollection,
  onDeleteRequest,
  onSaveEnvironment,
  onActivateEnvironment,
  onDeleteEnvironment,
  onClearHistory,
  onLoadHistory,
}: Props): React.ReactElement {
  const [tab, setTab] = useState<PaneTab>("collections");
  const [newColName, setNewColName] = useState("");
  const [showCurlImport, setShowCurlImport] = useState(false);
  const [curlInput, setCurlInput] = useState("");
  const [curlError, setCurlError] = useState<string | null>(null);

  // Environment editor state
  const [editingEnvId, setEditingEnvId] = useState<string | null>(null);
  const [envName, setEnvName] = useState("");
  const [envVars, setEnvVars] = useState<StoredEnvVar[]>([
    { key: "BASE_URL", value: "https://httpbin.org", secret: false, enabled: true },
  ]);

  const startNewEnv = (): void => {
    setEditingEnvId("new");
    setEnvName("Local");
    setEnvVars([{ key: "BASE_URL", value: "http://localhost:8080", secret: false, enabled: true }]);
  };

  const startEditEnv = (env: StoredEnvironment): void => {
    setEditingEnvId(env.id);
    setEnvName(env.name);
    setEnvVars(
      env.vars.length > 0
        ? env.vars.map((v) => ({ ...v }))
        : [{ key: "", value: "", secret: false, enabled: true }],
    );
  };

  const handleSaveEnv = async (e: React.FormEvent): Promise<void> => {
    e.preventDefault();
    if (!envName.trim()) return;
    await onSaveEnvironment({
      id: editingEnvId && editingEnvId !== "new" ? editingEnvId : undefined,
      name: envName.trim(),
      is_active: editingEnvId === "new" ? environments.length === 0 : editingEnvId === activeEnvId,
      vars: envVars.filter((v) => v.key.trim() !== ""),
    });
    setEditingEnvId(null);
  };

  const handleImportCurl = (e: React.FormEvent): void => {
    e.preventDefault();
    try {
      const parsed = parseCurl(curlInput);
      onSelectDraft(parsed);
      setCurlInput("");
      setCurlError(null);
      setShowCurlImport(false);
    } catch (err) {
      setCurlError(err instanceof Error ? err.message : "Could not parse cURL command.");
    }
  };

  return (
    <aside
      aria-label="API Client workspace"
      className="flex flex-col rounded-panel border border-edge bg-raised"
    >
      <div className="flex border-b border-edge p-1.5" role="tablist" aria-label="Workspace tabs">
        {(
          [
            { id: "collections", label: "Collections" },
            { id: "environments", label: "Envs" },
            { id: "history", label: "History" },
          ] as const
        ).map((t) => (
          <button
            key={t.id}
            type="button"
            role="tab"
            aria-selected={tab === t.id}
            onClick={() => setTab(t.id)}
            className={`flex-1 rounded-field px-2 py-1.5 text-xs font-medium transition-colors duration-100 ${
              tab === t.id ? "bg-sunken text-ink" : "text-ink-soft hover:text-ink"
            }`}
          >
            {t.label}
          </button>
        ))}
      </div>

      <div className="flex items-center gap-1.5 border-b border-edge px-3 py-2">
        <button
          type="button"
          onClick={() => setShowCurlImport((v) => !v)}
          className="flex-1 rounded-field border border-edge bg-sunken px-2.5 py-1.5 text-xs font-medium text-ink transition-colors duration-100 hover:bg-surface"
        >
          Import cURL
        </button>
        <button
          type="button"
          onClick={() => onSelectDraft(mcpPresets()[0]!)}
          className="rounded-field border border-edge bg-sunken px-2.5 py-1.5 text-xs font-medium text-signal transition-colors duration-100 hover:bg-surface"
          title="Load MCP JSON-RPC 2.0 preset"
        >
          MCP Preset
        </button>
      </div>

      {showCurlImport && (
        <form onSubmit={handleImportCurl} className="space-y-2 border-b border-edge bg-sunken p-3">
          <label className="block">
            <span className="label">Paste cURL command</span>
            <textarea
              rows={4}
              value={curlInput}
              onChange={(e) => setCurlInput(e.target.value)}
              placeholder="curl -X POST https://api.example.com/v1/items -H 'Content-Type: application/json' -d '{&quot;ok&quot;:true}'"
              className="tabular mt-1 block w-full rounded-field border border-edge bg-raised p-2 text-xs text-ink focus:border-signal focus:outline-none"
            />
          </label>
          {curlError && (
            <p role="alert" className="text-xs text-bad">
              {curlError}
            </p>
          )}
          <div className="flex justify-end gap-1.5">
            <button
              type="button"
              onClick={() => {
                setShowCurlImport(false);
                setCurlError(null);
              }}
              className="rounded-field border border-edge px-2.5 py-1 text-xs text-ink-soft hover:text-ink"
            >
              Cancel
            </button>
            <button
              type="submit"
              className="rounded-field bg-signal px-2.5 py-1 text-xs font-medium text-raised dark:text-surface"
            >
              Load request
            </button>
          </div>
        </form>
      )}

      <div className="flex-1 overflow-y-auto p-3">
        {tab === "collections" && (
          <div className="space-y-3">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!newColName.trim()) return;
                void onCreateCollection(newColName.trim());
                setNewColName("");
              }}
              className="flex gap-1.5"
            >
              <input
                value={newColName}
                onChange={(e) => setNewColName(e.target.value)}
                placeholder="New collection…"
                aria-label="New collection name"
                className="min-w-0 flex-1 rounded-field border border-edge bg-sunken px-2.5 py-1.5 text-xs text-ink placeholder:text-ink-faint focus:border-signal focus:outline-none"
              />
              <button
                type="submit"
                disabled={!newColName.trim()}
                aria-label="Create collection"
                className="inline-flex items-center justify-center rounded-field border border-edge bg-sunken px-2 text-ink hover:bg-surface disabled:opacity-50"
              >
                <Icon name="plus" className="size-3.5" />
              </button>
            </form>

            {collections.length === 0 ? (
              <p className="text-xs text-ink-faint">
                Create a collection to save and organize API requests.
              </p>
            ) : (
              <ul className="space-y-2.5">
                {collections.map((col) => {
                  const colReqs = requests.filter((r) => r.collection_id === col.id);
                  return (
                    <li key={col.id} className="rounded-field border border-edge bg-sunken p-2">
                      <div className="flex items-center justify-between gap-2">
                        <span className="truncate text-xs font-semibold text-ink">{col.name}</span>
                        <button
                          type="button"
                          onClick={() => void onDeleteCollection(col.id)}
                          aria-label={`Delete collection ${col.name}`}
                          className="text-ink-faint hover:text-bad"
                        >
                          <Icon name="trash" className="size-3.5" />
                        </button>
                      </div>

                      {colReqs.length === 0 ? (
                        <p className="mt-1.5 text-[0.7rem] text-ink-faint">No saved requests</p>
                      ) : (
                        <ul className="mt-1.5 space-y-1">
                          {colReqs.map((req) => (
                            <li key={req.id} className="flex items-center gap-1">
                              <button
                                type="button"
                                onClick={() => onSelectRequest(req)}
                                className="flex min-w-0 flex-1 items-center gap-1.5 rounded px-1.5 py-1 text-left text-xs text-ink-soft hover:bg-raised hover:text-ink"
                              >
                                <span className="tabular shrink-0 text-[0.65rem] font-semibold uppercase text-signal">
                                  {req.protocol === "rest" ? req.method : req.protocol.slice(0, 3)}
                                </span>
                                <span className="truncate">{req.name}</span>
                              </button>
                              <button
                                type="button"
                                onClick={() => void onDeleteRequest(req.id)}
                                aria-label={`Delete request ${req.name}`}
                                className="shrink-0 p-0.5 text-ink-faint hover:text-bad"
                              >
                                <Icon name="close" className="size-3" />
                              </button>
                            </li>
                          ))}
                        </ul>
                      )}
                    </li>
                  );
                })}
              </ul>
            )}

            <div className="border-t border-edge pt-3">
              <p className="label">Quick MCP presets</p>
              <ul className="mt-1.5 space-y-1">
                {mcpPresets().map((preset) => (
                  <li key={preset.name}>
                    <button
                      type="button"
                      onClick={() => onSelectDraft(preset)}
                      className="flex w-full items-center gap-1.5 rounded px-2 py-1 text-left text-xs text-ink-soft hover:bg-sunken hover:text-ink"
                    >
                      <span className="tabular text-[0.65rem] font-semibold uppercase text-signal">
                        RPC
                      </span>
                      <span className="truncate">{preset.name}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          </div>
        )}

        {tab === "environments" && (
          <div className="space-y-3">
            <div className="flex items-center justify-between">
              <span className="label">Environments</span>
              <button
                type="button"
                onClick={startNewEnv}
                className="inline-flex items-center gap-1 rounded-field border border-edge bg-sunken px-2 py-1 text-xs font-medium text-ink hover:bg-surface"
              >
                <Icon name="plus" className="size-3" />
                New
              </button>
            </div>

            {editingEnvId && (
              <form
                onSubmit={(e) => void handleSaveEnv(e)}
                className="space-y-2 rounded-field border border-signal/40 bg-sunken p-2.5"
              >
                <input
                  value={envName}
                  onChange={(e) => setEnvName(e.target.value)}
                  placeholder="Environment name"
                  required
                  className="block w-full rounded-field border border-edge bg-raised px-2 py-1 text-xs text-ink focus:border-signal focus:outline-none"
                />
                <div className="space-y-1.5">
                  {envVars.map((v, idx) => (
                    <div key={idx} className="space-y-1 rounded border border-edge bg-raised p-1.5">
                      <div className="flex gap-1">
                        <input
                          value={v.key}
                          onChange={(e) => {
                            const next = [...envVars];
                            next[idx] = { ...v, key: e.target.value };
                            setEnvVars(next);
                          }}
                          placeholder="KEY"
                          className="tabular min-w-0 flex-1 rounded border border-edge bg-sunken px-1.5 py-1 text-xs text-ink"
                        />
                        <label className="flex items-center gap-1 text-[0.65rem] text-ink-soft">
                          <input
                            type="checkbox"
                            checked={v.secret}
                            onChange={(e) => {
                              const next = [...envVars];
                              next[idx] = { ...v, secret: e.target.checked };
                              setEnvVars(next);
                            }}
                            className="accent-signal"
                          />
                          Secret
                        </label>
                      </div>
                      <input
                        type={v.secret ? "password" : "text"}
                        value={v.value}
                        onChange={(e) => {
                          const next = [...envVars];
                          next[idx] = { ...v, value: e.target.value };
                          setEnvVars(next);
                        }}
                        placeholder={
                          v.secret && v.has_value ? "Saved (leave blank to keep)" : "value"
                        }
                        className="tabular block w-full rounded border border-edge bg-sunken px-1.5 py-1 text-xs text-ink"
                      />
                    </div>
                  ))}
                </div>
                <button
                  type="button"
                  onClick={() =>
                    setEnvVars([...envVars, { key: "", value: "", secret: false, enabled: true }])
                  }
                  className="text-xs text-signal hover:underline"
                >
                  + Add variable
                </button>
                <div className="flex justify-end gap-1.5 pt-1">
                  <button
                    type="button"
                    onClick={() => setEditingEnvId(null)}
                    className="rounded border border-edge px-2 py-1 text-xs text-ink-soft"
                  >
                    Cancel
                  </button>
                  <button
                    type="submit"
                    className="rounded bg-signal px-2.5 py-1 text-xs font-medium text-raised dark:text-surface"
                  >
                    Save
                  </button>
                </div>
              </form>
            )}

            {environments.length === 0 ? (
              <p className="text-xs text-ink-faint">
                Define <code className="tabular">{"{{BASE_URL}}"}</code> or encrypted secrets for
                reuse across requests.
              </p>
            ) : (
              <ul className="space-y-2">
                {environments.map((env) => (
                  <li
                    key={env.id}
                    className={`rounded-field border p-2 ${
                      env.id === activeEnvId
                        ? "border-signal bg-signal-soft/30"
                        : "border-edge bg-sunken"
                    }`}
                  >
                    <div className="flex items-center justify-between gap-2">
                      <button
                        type="button"
                        onClick={() => void onActivateEnvironment(env.id)}
                        className="min-w-0 flex-1 text-left text-xs font-medium text-ink"
                      >
                        {env.name}
                        {env.id === activeEnvId && (
                          <span className="ml-1.5 text-[0.65rem] font-semibold uppercase text-signal">
                            Active
                          </span>
                        )}
                      </button>
                      <button
                        type="button"
                        onClick={() => startEditEnv(env)}
                        className="text-xs text-ink-soft hover:text-ink"
                      >
                        Edit
                      </button>
                      <button
                        type="button"
                        onClick={() => void onDeleteEnvironment(env.id)}
                        aria-label={`Delete environment ${env.name}`}
                        className="text-ink-faint hover:text-bad"
                      >
                        <Icon name="trash" className="size-3.5" />
                      </button>
                    </div>
                    <p className="tabular mt-1 text-[0.7rem] text-ink-faint">
                      {env.vars.length} {env.vars.length === 1 ? "variable" : "variables"}
                    </p>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}

        {tab === "history" && (
          <div className="space-y-2.5">
            <div className="flex items-center justify-between">
              <span className="label">Recent runs</span>
              {history.length > 0 && (
                <button
                  type="button"
                  onClick={() => void onClearHistory()}
                  className="text-xs text-ink-soft hover:text-bad"
                >
                  Clear
                </button>
              )}
            </div>

            {history.length === 0 ? (
              <p className="text-xs text-ink-faint">Executed requests appear here (secrets scrubbed).</p>
            ) : (
              <ul className="space-y-1.5">
                {history.map((entry) => (
                  <li key={entry.id}>
                    <button
                      type="button"
                      onClick={() => onLoadHistory(entry)}
                      className="block w-full rounded-field border border-edge bg-sunken p-2 text-left transition-colors duration-100 hover:bg-surface"
                    >
                      <div className="flex items-center justify-between gap-2">
                        <span className="tabular text-[0.7rem] font-semibold uppercase text-signal">
                          {entry.method || entry.protocol}
                        </span>
                        <span
                          className={`tabular text-[0.7rem] font-semibold ${
                            entry.status_code >= 200 && entry.status_code < 400
                              ? "text-ok"
                              : "text-bad"
                          }`}
                        >
                          {entry.status_code || "ERR"}
                        </span>
                      </div>
                      <p className="tabular mt-0.5 truncate text-xs text-ink">{entry.url}</p>
                      <p className="tabular mt-0.5 text-[0.6875rem] text-ink-faint">
                        {entry.duration_ms} ms · {formatRelativeTime(entry.created_at)}
                      </p>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
      </div>
    </aside>
  );
}
