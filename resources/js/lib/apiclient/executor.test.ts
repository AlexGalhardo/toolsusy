import { expect, test } from "bun:test";

import {
  formatGraphQLTypeRef,
  mcpPresets,
  parseGraphQLIntrospection,
  prettyPrintBody,
  RESPONSE_PREVIEW_LIMIT,
  truncatePreview,
} from "./executor";

test("truncatePreview enforces the 16 KB inline preview cap and reports full byte size", () => {
  const small = "hello world";
  expect(truncatePreview(small)).toEqual({
    text: small,
    truncated: false,
    totalBytes: 11,
  });

  const huge = "x".repeat(RESPONSE_PREVIEW_LIMIT + 500);
  const sliced = truncatePreview(huge);
  expect(sliced.truncated).toBe(true);
  expect(sliced.text.length).toBe(RESPONSE_PREVIEW_LIMIT);
  expect(sliced.totalBytes).toBe(RESPONSE_PREVIEW_LIMIT + 500);
});

test("prettyPrintBody indents JSON and preserves non-JSON text", () => {
  expect(prettyPrintBody('{"a":1,"b":[2,3]}', "application/json")).toBe(
    '{\n  "a": 1,\n  "b": [\n    2,\n    3\n  ]\n}',
  );
  expect(prettyPrintBody("<html>ok</html>", "text/html")).toBe("<html>ok</html>");
});

test("mcpPresets returns ready-to-run MCP JSON-RPC 2.0 presets", () => {
  const presets = mcpPresets("http://localhost:9000/mcp");
  expect(presets).toHaveLength(3);
  expect(presets.map((p) => p.jsonrpc.method)).toEqual(["initialize", "tools/list", "tools/call"]);
  expect(presets.every((p) => p.protocol === "jsonrpc" && p.url === "http://localhost:9000/mcp")).toBe(true);
});

test("parseGraphQLIntrospection and formatGraphQLTypeRef normalize schema trees", () => {
  expect(
    formatGraphQLTypeRef({
      kind: "NON_NULL",
      ofType: { kind: "LIST", ofType: { kind: "NON_NULL", ofType: { kind: "SCALAR", name: "String" } } },
    }),
  ).toBe("[String!]!");

  const schema = parseGraphQLIntrospection({
    data: {
      __schema: {
        queryType: { name: "Query" },
        mutationType: { name: "Mutation" },
        types: [
          { kind: "OBJECT", name: "__Schema", fields: [] },
          {
            kind: "OBJECT",
            name: "Query",
            fields: [{ name: "ping", type: { kind: "SCALAR", name: "String" } }],
          },
          {
            kind: "OBJECT",
            name: "Mutation",
            fields: [{ name: "reset", type: { kind: "SCALAR", name: "Boolean" } }],
          },
        ],
      },
    },
  });

  expect(schema.query_type).toBe("Query");
  expect(schema.queries?.map((q) => q.name)).toEqual(["ping"]);
  expect(schema.mutations?.map((m) => m.name)).toEqual(["reset"]);
  expect(schema.types?.some((t) => t.name.startsWith("__"))).toBe(false);
});
