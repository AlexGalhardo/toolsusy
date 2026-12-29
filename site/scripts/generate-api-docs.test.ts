import assert from "node:assert/strict";
import { test } from "node:test";
import { describe, exampleOf, neutral, slug, toolPage } from "./generate-api-docs.ts";

test("describe preserves the final character when a sentence has no trailing period", () => {
	assert.equal(describe(undefined, "output format"), "Output format");
	assert.equal(describe(undefined, "Output format."), "Output format");
	assert.equal(
		describe({ type: "integer", minimum: 1, maximum: 100, default: 80 }, "quality level"),
		"Quality level. min 1; max 100; default `80`",
	);
	assert.equal(
		describe({ type: "string", enum: ["png", "webp"], description: "target format." }),
		"Target format. one of `png`, `webp`",
	);
});

test("exampleOf prefers examples, defaults, and enums before type placeholders", () => {
	assert.equal(exampleOf({ type: "string", examples: ["custom"] }), "custom");
	assert.equal(exampleOf({ type: "boolean", default: false }), false);
	assert.equal(exampleOf({ type: "string", enum: ["first", "second"] }), "first");
	assert.equal(exampleOf({ type: "string", format: "date-time" }), "2026-01-02T15:04:05Z");
	assert.equal(exampleOf({ type: "integer", minimum: 5 }), 5);
	assert.deepEqual(
		exampleOf({
			type: "object",
			required: ["a"],
			properties: { a: { type: "string" }, b: { type: "integer" } },
		}),
		{ a: "text", b: 1 },
	);
});

test("slug generates GitHub-compatible heading anchors", () => {
	assert.equal(slug("LinkStarted"), "linkstarted");
	assert.equal(slug("Conversion Error Codes"), "conversion-error-codes");
});

test("neutral strips real third-party and placeholder hosts from OpenAPI examples", () => {
	assert.equal(
		neutral("https://www.youtube.com/watch?v=dQw4w9WgXcQ"),
		"https://example.com/video",
	);
	assert.equal(
		neutral("https://i.ytimg.com/vi/abc/hqdefault.jpg"),
		"https://example.com/thumbnail.jpg",
	);
	assert.equal(
		neutral("https://tools.example.com/api/v1/tools"),
		"http://localhost:3000/api/v1/tools",
	);
});

test("toolPage emits pretty-printed JSON for MCP call and result examples", () => {
	const mdx = toolPage({
		name: "pdf-crop",
		title: "Crop a PDF",
		summary: "Crop pages of a PDF.",
		group: "PDF tools",
		kind: "pipeline",
		area: "pdf",
		command: "crop",
		operation: "tools.pdf-crop",
		files: { field: "file", min: 1, max: 1 },
	});
	assert.match(mdx, /"method": "tools\/call"/);
	assert.match(mdx, /"name": "pdf-crop"/);
	assert.match(mdx, /"structuredContent": \{/);
	assert.match(mdx, /\n\s+"conversion_id": /);
});
