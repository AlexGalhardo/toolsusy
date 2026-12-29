import { expect, test } from "bun:test";

import { formatFallbackMarkdown, isSafeGitHubIssueURL, type TelemetryReport } from "./errorReports";

test("isSafeGitHubIssueURL only permits https://github.com links", () => {
  expect(
    isSafeGitHubIssueURL(
      "https://github.com/AlexGalhardo/toolsusy/issues/new?labels=auto-report&title=Bug",
    ),
  ).toBe(true);
  expect(isSafeGitHubIssueURL("https://github.com/AlexGalhardo/toolsusy/issues/42")).toBe(true);

  expect(isSafeGitHubIssueURL("http://github.com/AlexGalhardo/toolsusy/issues/42")).toBe(false);
  expect(isSafeGitHubIssueURL("javascript:alert(1)")).toBe(false);
  expect(isSafeGitHubIssueURL("data:text/html,<script>alert(1)</script>")).toBe(false);
  expect(isSafeGitHubIssueURL("https://evil.example/AlexGalhardo/toolsusy/issues/1")).toBe(false);
  expect(isSafeGitHubIssueURL("")).toBe(false);
  expect(isSafeGitHubIssueURL(undefined)).toBe(false);
});

test("formatFallbackMarkdown preserves server markdown when present and builds fallback otherwise", () => {
  const base: TelemetryReport = {
    id: "rep-1",
    fingerprint: "abcdef0123456789",
    area: "web",
    target: "Tools/ApiClient",
    title: "[web] Tools/ApiClient: boom",
    message: "TypeError: cannot read property",
    app_version: "0.13.0",
    os: "windows",
    arch: "amd64",
    occurred_at: "2026-12-29T15:28:14Z",
    markdown: "## Custom\n\nBody\n",
  };

  expect(formatFallbackMarkdown(base)).toBe("## Custom\n\nBody\n");

  const fallback = formatFallbackMarkdown({ ...base, markdown: "" });
  expect(fallback).toContain("## Summary");
  expect(fallback).toContain("`Tools/ApiClient`");
  expect(fallback).toContain("TypeError: cannot read property");
  expect(fallback).toContain("<!-- toolsusy-fp:abcdef0123456789 -->");
});
