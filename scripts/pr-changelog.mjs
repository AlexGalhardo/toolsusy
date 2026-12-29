#!/usr/bin/env node
// Generates a Keep a Changelog 1.1.0 summary (matching cliff.toml) with linked
// commits for a pull request range:
//
//   node scripts/pr-changelog.mjs <base>..<head> [version-heading]
//
// Every commit in the range is grouped by Conventional Commit type (Added,
// Changed, Deprecated, Removed, Fixed, Security, Documentation, Maintenance)
// and linked to https://github.com/<repo>/commit/<sha>.
import { execFileSync } from "node:child_process";

const range = process.argv[2] || "origin/main..HEAD";
const heading = process.argv[3] || "";
const repo = process.env.GITHUB_REPOSITORY || "AlexGalhardo/transylo";

const SEP = "\x1f";
const REC = "\x1e";
const raw = execFileSync(
	"git",
	["log", "--reverse", `--format=%H${SEP}%s${SEP}%b${REC}`, range],
	{ encoding: "utf8" },
);

const GROUPS = [
	{ key: "Added", order: 0 },
	{ key: "Changed", order: 1 },
	{ key: "Deprecated", order: 2 },
	{ key: "Removed", order: 3 },
	{ key: "Fixed", order: 4 },
	{ key: "Security", order: 5 },
	{ key: "Documentation", order: 6 },
	{ key: "Maintenance", order: 7 },
];

const buckets = new Map(GROUPS.map((g) => [g.key, []]));
const headerRe = /^([a-z]+)(?:\(([^)]+)\))?(!)?:\s*(.+)$/;

for (const record of raw.split(REC)) {
	const trimmed = record.trim();
	if (!trimmed) continue;
	const [sha, subject, body = ""] = trimmed.split(SEP);
	if (!sha || !subject) continue;

	const match = headerRe.exec(subject.trim());
	if (!match) continue;
	const [, type, scope = "", bang = "", descRaw] = match;
	if (type === "chore" && scope === "release") continue;

	const desc = descRaw.charAt(0).toUpperCase() + descRaw.slice(1);
	const breaking = Boolean(bang) || /^BREAKING CHANGE:/m.test(body);

	let group = "Maintenance";
	if (/security/i.test(body)) group = "Security";
	else if (/^Deprecated/m.test(body)) group = "Deprecated";
	else if (type === "feat") group = "Added";
	else if (type === "perf" || type === "refactor") group = "Changed";
	else if (type === "revert") group = "Removed";
	else if (type === "fix") group = "Fixed";
	else if (type === "docs") group = "Documentation";

	const short = sha.slice(0, 7);
	const prefix = `${breaking ? "**BREAKING:** " : ""}${scope ? `**${scope}:** ` : ""}`;
	const line = `- ${prefix}${desc} ([${short}](https://github.com/${repo}/commit/${sha}))`;
	buckets.get(group).push(line);
}

const out = [];
if (heading) {
	out.push(`## ${heading}`);
	out.push("");
}

for (const { key } of GROUPS) {
	const items = buckets.get(key);
	if (!items || items.length === 0) continue;
	out.push(`### ${key}`);
	out.push("");
	out.push(...items);
	out.push("");
}

process.stdout.write(out.join("\n").trimEnd() + "\n");
