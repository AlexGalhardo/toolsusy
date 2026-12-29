import { expect, test } from "bun:test";

import { formatCurl, parseCurl } from "./curl";
import { createDefaultDraft } from "./types";

test("parseCurl parses method, headers, bearer auth, query params, and JSON body", () => {
  const cmd = `curl -X POST \\
    -H 'Authorization: Bearer tok_secret_123' \\
    -H 'Content-Type: application/json' \\
    --data-raw '{"hello":"world"}' \\
    'https://api.example.com/v1/echo?lang=en&limit=10'`;

  const parsed = parseCurl(cmd);

  expect(parsed.method).toBe("POST");
  expect(parsed.url).toBe("https://api.example.com/v1/echo");
  expect(parsed.auth).toEqual({ type: "bearer", token: "tok_secret_123" });
  expect(parsed.query_params).toEqual([
    { key: "lang", value: "en", enabled: true },
    { key: "limit", value: "10", enabled: true },
  ]);
  expect(parsed.body.mode).toBe("json");
  expect(parsed.body.raw).toBe('{"hello":"world"}');
});

test("formatCurl generates POSIX and PowerShell commands and masks secrets when requested", () => {
  const draft = createDefaultDraft();
  draft.method = "POST";
  draft.url = "https://api.example.com/v1/items";
  draft.auth = { type: "bearer", token: "super-secret-token" };
  draft.headers = [{ key: "Accept", value: "application/json", enabled: true }];
  draft.body = { mode: "json", raw: '{"ok":true}', content_type: "application/json", form: [] };

  const posixMasked = formatCurl(draft, { shell: "posix", maskSecrets: true, multiline: true });
  expect(posixMasked).toContain("curl");
  expect(posixMasked).toContain("-X POST");
  expect(posixMasked).toContain("Authorization: Bearer ***");
  expect(posixMasked).not.toContain("super-secret-token");

  const ps = formatCurl(draft, { shell: "powershell", maskSecrets: false, multiline: true });
  expect(ps).toContain("curl.exe");
  expect(ps).toContain("super-secret-token");
  expect(ps).toContain(" `\n  ");
});

test("formatCurl encodes GraphQL and JSON-RPC requests as POST JSON payloads", () => {
  const gql = createDefaultDraft();
  gql.protocol = "graphql";
  gql.url = "https://api.example.com/graphql";
  gql.graphql = { query: "query { viewer { id } }", variables: '{"id":1}' };

  const gqlCurl = formatCurl(gql);
  expect(gqlCurl).toContain("-X POST");
  expect(gqlCurl).toContain("viewer");

  const rpc = createDefaultDraft();
  rpc.protocol = "jsonrpc";
  rpc.url = "http://localhost:8080/mcp";
  rpc.jsonrpc = { version: "2.0", method: "tools/list", params: "{}", id: "7" };

  const rpcCurl = formatCurl(rpc);
  expect(rpcCurl).toContain('"jsonrpc":"2.0"');
  expect(rpcCurl).toContain('"method":"tools/list"');
});
