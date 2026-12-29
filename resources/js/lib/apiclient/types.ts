/** Protocols supported by the Web API Client Workbench. */
export type Protocol = "rest" | "graphql" | "jsonrpc" | "websocket" | "sse";

/** ExecutionMode selects Direct Browser execution (default) vs SSRF-hardened Server Relay. */
export type ExecutionMode = "browser" | "relay";

export type AuthType = "none" | "bearer" | "basic" | "apikey";

export type APIKeyPlacement = "header" | "query";

export type BodyMode = "none" | "json" | "text" | "form" | "raw";

export interface KeyValue {
  key: string;
  value: string;
  enabled: boolean;
  secret?: boolean;
}

export interface AuthConfig {
  type: AuthType;
  token?: string;
  username?: string;
  password?: string;
  api_key_name?: string;
  api_key_value?: string;
  api_key_in?: APIKeyPlacement;
}

export interface BodyConfig {
  mode: BodyMode;
  raw?: string;
  content_type?: string;
  form?: KeyValue[];
}

export interface GraphQLConfig {
  query: string;
  operation_name?: string;
  variables?: string;
}

export interface JSONRPCConfig {
  version?: string;
  method: string;
  params?: string;
  id?: string;
  notification?: boolean;
  batch_mode?: boolean;
  batch_json?: string;
}

export interface ApiRequestDraft {
  id?: string;
  collection_id?: string;
  name: string;
  protocol: Protocol;
  method: string;
  url: string;
  headers: KeyValue[];
  query_params: KeyValue[];
  auth: AuthConfig;
  body: BodyConfig;
  graphql: GraphQLConfig;
  jsonrpc: JSONRPCConfig;
  subprotocols?: string[];
}

export interface ResponseTiming {
  dns_ms: number;
  tcp_ms: number;
  tls_ms: number;
  ttfb_ms: number;
  total_ms: number;
}

export interface ApiResponseView {
  status_code: number;
  status: string;
  proto?: string;
  headers: Record<string, string[]>;
  body: string;
  content_type: string;
  size_bytes: number;
  truncated: boolean;
  final_url: string;
  redirect_count: number;
  timing: ResponseTiming;
  mode: ExecutionMode;
  unresolved_vars?: string[];
}

export interface StreamEventItem {
  id: string;
  direction: "in" | "out" | "system";
  event?: string;
  data: string;
  timestamp: string;
}

export interface GraphQLTypeRef {
  kind: string;
  name?: string;
  ofType?: GraphQLTypeRef | null;
}

export interface GraphQLInputValue {
  name: string;
  description?: string;
  type: GraphQLTypeRef;
  defaultValue?: string | null;
}

export interface GraphQLField {
  name: string;
  description?: string;
  args?: GraphQLInputValue[];
  type: GraphQLTypeRef;
  isDeprecated?: boolean;
}

export interface GraphQLType {
  kind: string;
  name: string;
  description?: string;
  fields?: GraphQLField[];
  inputFields?: GraphQLInputValue[];
}

export interface GraphQLSchema {
  query_type?: string;
  mutation_type?: string;
  subscription_type?: string;
  queries?: GraphQLField[];
  mutations?: GraphQLField[];
  subscriptions?: GraphQLField[];
  types?: GraphQLType[];
}

export interface StoredCollection {
  id: string;
  name: string;
  description: string;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

export interface StoredRequest {
  id: string;
  collection_id: string;
  folder_path: string;
  name: string;
  protocol: Protocol;
  method: string;
  url: string;
  config: Partial<ApiRequestDraft>;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

export interface StoredEnvVar {
  key: string;
  value: string;
  secret: boolean;
  enabled: boolean;
  has_value?: boolean;
}

export interface StoredEnvironment {
  id: string;
  name: string;
  is_active: boolean;
  vars: StoredEnvVar[];
  created_at: string;
  updated_at: string;
}

export interface StoredHistoryEntry {
  id: string;
  protocol: Protocol;
  method: string;
  url: string;
  actor_kind: string;
  actor_label: string;
  status_code: number;
  duration_ms: number;
  bytes_out: number;
  request_snapshot: Partial<ApiRequestDraft>;
  created_at: string;
}

/** createDefaultDraft returns a clean starting REST request draft. */
export function createDefaultDraft(): ApiRequestDraft {
  return {
    name: "Untitled request",
    protocol: "rest",
    method: "GET",
    url: "https://httpbin.org/get",
    headers: [{ key: "Accept", value: "application/json", enabled: true }],
    query_params: [],
    auth: { type: "none" },
    body: { mode: "none", raw: "", content_type: "application/json", form: [] },
    graphql: {
      query: "query {\n  __typename\n}",
      operation_name: "",
      variables: "{}",
    },
    jsonrpc: {
      version: "2.0",
      method: "tools/list",
      params: "{}",
      id: "1",
      notification: false,
      batch_mode: false,
      batch_json: "[]",
    },
    subprotocols: [],
  };
}
