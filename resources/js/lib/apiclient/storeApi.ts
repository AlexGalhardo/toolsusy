import { request } from "../conversions";
import type {
  ApiRequestDraft,
  StoredCollection,
  StoredEnvVar,
  StoredEnvironment,
  StoredHistoryEntry,
  StoredRequest,
} from "./types";

export function listCollections(): Promise<{ data: StoredCollection[] }> {
  return request("/api/v1/apiclient/collections");
}

export function createCollection(name: string, description = ""): Promise<StoredCollection> {
  return request("/api/v1/apiclient/collections", {
    method: "POST",
    body: JSON.stringify({ name, description }),
  });
}

export function updateCollection(
  id: string,
  name: string,
  description = "",
): Promise<StoredCollection> {
  return request(`/api/v1/apiclient/collections/${encodeURIComponent(id)}`, {
    method: "PUT",
    body: JSON.stringify({ name, description }),
  });
}

export function deleteCollection(id: string): Promise<void> {
  return request(`/api/v1/apiclient/collections/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export function listRequests(collectionId?: string): Promise<{ data: StoredRequest[] }> {
  const qs = collectionId ? `?collection_id=${encodeURIComponent(collectionId)}` : "";
  return request(`/api/v1/apiclient/requests${qs}`);
}

export function saveRequest(draft: ApiRequestDraft, collectionId: string): Promise<StoredRequest> {
  return request("/api/v1/apiclient/requests", {
    method: "POST",
    body: JSON.stringify({
      id: draft.id ?? "",
      collection_id: collectionId,
      name: draft.name.trim() || `${draft.method} ${draft.url}`,
      protocol: draft.protocol,
      method: draft.method,
      url: draft.url,
      config: draft,
    }),
  });
}

export function deleteRequest(id: string): Promise<void> {
  return request(`/api/v1/apiclient/requests/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export function listEnvironments(): Promise<{ data: StoredEnvironment[] }> {
  return request("/api/v1/apiclient/environments");
}

export function saveEnvironment(input: {
  id?: string;
  name: string;
  is_active: boolean;
  vars: StoredEnvVar[];
}): Promise<StoredEnvironment> {
  return request("/api/v1/apiclient/environments", {
    method: "POST",
    body: JSON.stringify(input),
  });
}

export function setActiveEnvironment(id: string): Promise<{ active_id: string }> {
  return request(`/api/v1/apiclient/environments/${encodeURIComponent(id)}/active`, {
    method: "PUT",
    body: JSON.stringify({}),
  });
}

export function deleteEnvironment(id: string): Promise<void> {
  return request(`/api/v1/apiclient/environments/${encodeURIComponent(id)}`, {
    method: "DELETE",
  });
}

export function listHistory(limit = 50): Promise<{ data: StoredHistoryEntry[] }> {
  return request(`/api/v1/apiclient/history?limit=${limit}`);
}

export function recordBrowserHistory(entry: {
  protocol: string;
  method: string;
  url: string;
  status_code: number;
  duration_ms: number;
  bytes_out: number;
  request_snapshot: Partial<ApiRequestDraft>;
}): Promise<StoredHistoryEntry> {
  return request("/api/v1/apiclient/history", {
    method: "POST",
    body: JSON.stringify(entry),
  });
}

export function clearHistory(): Promise<void> {
  return request("/api/v1/apiclient/history", { method: "DELETE" });
}
