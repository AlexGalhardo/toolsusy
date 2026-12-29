import { expect, test } from "bun:test";

import { createDefaultDraft } from "./types";
import { buildEnvMap, isSensitiveHeader, redactDraft, resolveRequestDraft, resolveString } from "./vars";

test("resolveString performs deterministic single-pass substitution and tracks unresolved vars", () => {
  const vars = { BASE_URL: "https://api.example.com", VERSION: "v2", NESTED: "{{OTHER}}" };

  expect(resolveString("{{BASE_URL}}/{{VERSION}}/items", vars)).toEqual({
    value: "https://api.example.com/v2/items",
    unresolved: [],
  });

  // Single-pass: does not recursively expand values produced by earlier substitutions.
  expect(resolveString("{{NESTED}}", vars)).toEqual({
    value: "{{OTHER}}",
    unresolved: [],
  });

  expect(resolveString("{{MISSING_B}}/{{MISSING_A}}/{{MISSING_B}}", vars)).toEqual({
    value: "{{MISSING_B}}/{{MISSING_A}}/{{MISSING_B}}",
    unresolved: ["MISSING_A", "MISSING_B"],
  });
});

test("buildEnvMap skips disabled vars and masked empty secrets", () => {
  const map = buildEnvMap([
    { key: "BASE", value: "https://example.com", secret: false, enabled: true },
    { key: "OFF", value: "nope", secret: false, enabled: false },
    { key: "MASKED_SECRET", value: "", secret: true, enabled: true, has_value: true },
    { key: "LIVE_SECRET", value: "tok_123", secret: true, enabled: true },
  ]);

  expect(map).toEqual({
    BASE: "https://example.com",
    LIVE_SECRET: "tok_123",
  });
});

test("resolveRequestDraft substitutes placeholders across URL, headers, auth, and body without mutating input", () => {
  const draft = createDefaultDraft();
  draft.url = "{{HOST}}/v1/users";
  draft.headers = [{ key: "X-Tenant", value: "{{TENANT}}", enabled: true }];
  draft.auth = { type: "bearer", token: "{{TOKEN}}" };
  draft.body = { mode: "json", raw: '{"env":"{{ENV}}"}', content_type: "application/json", form: [] };

  const { request, unresolved } = resolveRequestDraft(draft, {
    HOST: "https://api.example.com",
    TENANT: "acme",
    ENV: "prod",
  });

  expect(request.url).toBe("https://api.example.com/v1/users");
  expect(request.headers[0]?.value).toBe("acme");
  expect(request.body.raw).toBe('{"env":"prod"}');
  expect(unresolved).toEqual(["TOKEN"]);
  // Original draft untouched.
  expect(draft.url).toBe("{{HOST}}/v1/users");
});

test("redactDraft masks credentials and sensitive headers", () => {
  expect(isSensitiveHeader("Authorization")).toBe(true);
  expect(isSensitiveHeader("X-API-Key")).toBe(true);
  expect(isSensitiveHeader("Accept")).toBe(false);

  const draft = createDefaultDraft();
  draft.auth = { type: "bearer", token: "secret-bearer" };
  draft.headers = [
    { key: "Accept", value: "application/json", enabled: true },
    { key: "Cookie", value: "sid=xyz", enabled: true },
  ];

  const redacted = redactDraft(draft);
  expect(redacted.auth.token).toBe("***");
  expect(redacted.headers[0]?.value).toBe("application/json");
  expect(redacted.headers[1]?.value).toBe("***");
});
