import assert from "node:assert/strict";
import { test } from "node:test";
import { RELEASE_VERSION, dockerRunCommand, installerDownloadUrls } from "../lib/latest-release.ts";

test("the Docker command sets APP_KEY and starts the compose stack", () => {
	const cmd = dockerRunCommand();
	assert.ok(cmd.includes('APP_KEY="base64:$(openssl rand -base64 32)"'));
	assert.ok(cmd.includes("docker compose up -d --build --wait"));
	assert.equal(cmd.split("\n").length, 2);
});

test("installer download URLs point directly to release assets for the current version", () => {
	const urls = installerDownloadUrls();
	const slug = RELEASE_VERSION.replaceAll(".", "-");
	assert.equal(
		urls.windows,
		`https://github.com/AlexGalhardo/toolsusy/releases/download/v${RELEASE_VERSION}/toolsusy-${slug}-windows-amd64-setup.exe`,
	);
	assert.equal(
		urls.macos,
		`https://github.com/AlexGalhardo/toolsusy/releases/download/v${RELEASE_VERSION}/toolsusy-${slug}-darwin-arm64.dmg`,
	);
	assert.equal(
		urls.linux,
		`https://github.com/AlexGalhardo/toolsusy/releases/download/v${RELEASE_VERSION}/toolsusy-${slug}-linux-amd64.AppImage`,
	);
	for (const url of Object.values(urls)) {
		assert.ok(!url.endsWith("/releases/latest"), `expected direct installer URL, got ${url}`);
	}
});
