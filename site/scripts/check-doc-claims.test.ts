import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import test from "node:test";

const siteDir = path.join(import.meta.dirname, "..");
const repoRoot = path.join(siteDir, "..");
const docsRoot = path.join(siteDir, "content", "docs", "en");

type ToolEntry = { name: string; kind: string };

const tools = JSON.parse(
	fs.readFileSync(path.join(repoRoot, "internal", "toolkit", "tools.json"), "utf8"),
) as ToolEntry[];

const totalTools = tools.length;
const serverTools = tools.filter((t) => t.kind === "pipeline").length;
const browserTools = tools.filter((t) => t.kind === "browser").length;

function readDoc(rel: string): string {
	return fs.readFileSync(path.join(docsRoot, rel), "utf8");
}

function walkMdx(dir: string): string[] {
	return fs
		.readdirSync(dir, { withFileTypes: true })
		.flatMap((entry) =>
			entry.isDirectory()
				? walkMdx(path.join(dir, entry.name))
				: entry.name.endsWith(".mdx")
					? [path.join(dir, entry.name)]
					: [],
		);
}

test("prose tool counts match internal/toolkit/tools.json", () => {
	assert.equal(serverTools + browserTools, totalTools, "every tool is either pipeline or browser");

	const intro = readDoc("getting-started/introduction.mdx");
	assert.match(intro, new RegExp(`There are ${totalTools} tools: ${serverTools} run on the server and ${browserTools} run in the browser`));

	const quickStart = readDoc("getting-started/quick-start.mdx");
	assert.match(quickStart, new RegExp(`lists all ${totalTools}\\.`));

	const agentsMcp = readDoc("agents/mcp.mdx");
	assert.match(agentsMcp, new RegExp(`returns the ${totalTools} tools of the catalogue and \`tools/call\` runs the ${serverTools} that work on files`));

	const prompts = readDoc("prompts/overview.mdx");
	assert.match(prompts, new RegExp(`has all ${serverTools} pipeline tools`));

	const mcpConnect = readDoc("mcp/connect.mdx");
	assert.match(mcpConnect, new RegExp(`with ${totalTools} tools`));

	const desktopGuide = readDoc("guide/desktop.mdx");
	assert.match(desktopGuide, new RegExp(`all ${totalTools} tools`));
	assert.match(desktopGuide, new RegExp(`all ${browserTools} offline`));

	const mobileStudy = fs.readFileSync(path.join(repoRoot, "docs", "mobile-feasibility.md"), "utf8");
	assert.match(mobileStudy, new RegExp(`All ${totalTools} tools`));
});

test("English docs contain no stale tool counts or outdated Abilities claims", () => {
	const stalePatterns = [
		/\b55 tools\b/,
		/\b38 run on the server\b/,
		/\ball 55\b/,
		/\bNothing yet: the server accepts them\b/,
	];

	for (const file of walkMdx(docsRoot)) {
		const content = fs.readFileSync(file, "utf8");
		const rel = path.relative(docsRoot, file);
		for (const pattern of stalePatterns) {
			assert.doesNotMatch(content, pattern, `${rel} matched stale claim ${pattern}`);
		}
	}
});

test("site/README.md uses bun run instead of npm run", () => {
	const readme = fs.readFileSync(path.join(siteDir, "README.md"), "utf8");
	assert.doesNotMatch(readme, /\bnpm run\b/);
});
