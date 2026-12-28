import { expect, test } from "bun:test";
import { spawnSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";

const guard = fileURLToPath(new URL("require-bun.mjs", import.meta.url));

function install(agent?: string): { status: number | null; stderr: string } {
	const env = { ...process.env };
	delete env.npm_config_user_agent;
	if (agent !== undefined) env.npm_config_user_agent = agent;

	return spawnSync(process.execPath, [guard], { env, encoding: "utf8" });
}

test("Bun 1.5 may install", () => {
	for (const agent of ["bun/1.5.0 npm/? node/v26.12.1 win32 x64", "bun/1.5.7 npm/?"]) {
		const run = install(agent);
		expect(run.stderr).toBe("");
		expect(run.status).toBe(0);
	}
});

test("another package manager or Bun line is refused with the command to run", () => {
	const refused = [
		"npm/11.21.3 node/v24.0.0 linux x64",
		"pnpm/12.23.0 npm/? node/v24.0.0",
		"yarn/1.22.22 npm/? node/v24.0.0",
		"bun/1.4.3 npm/? node/v24.0.0",
		"bun/1.50.0 npm/?",
		"bun/2.0.0 npm/?",
		"",
		undefined,
	];
	for (const agent of refused) {
		const run = install(agent);
		expect(run.status).toBe(1);
		expect(run.stderr).toMatch(/Bun 1\.5 only.*bun install/s);
	}
});

test("package.json pins Bun and runs the guard before an install", () => {
	const pkg = JSON.parse(readFileSync(new URL("../package.json", import.meta.url), "utf8"));
	expect(pkg.packageManager).toBe("bun@1.5.0");
	expect(pkg.engines.bun).toBe("1.5.x");
	expect(pkg.scripts.preinstall).toBe("node scripts/require-bun.mjs");
});

test("the image copies the guard before it installs", () => {
	const dockerfile = readFileSync(new URL("../Dockerfile", import.meta.url), "utf8");
	const copy = dockerfile.indexOf("COPY scripts/require-bun.mjs scripts/");
	expect(copy).toBeGreaterThan(-1);
	expect(copy).toBeLessThan(dockerfile.indexOf("RUN bun install --frozen-lockfile"));
});
