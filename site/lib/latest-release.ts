import fs from "node:fs";
import path from "node:path";

export const REPO_URL = "https://github.com/AlexGalhardo/toolsusy";
export const IMAGE = "ghcr.io/alexgalhardo/toolsusy";

type RootPackageJson = { name?: string; version?: string };

function readRootVersion(): string {
	const candidates = [
		path.resolve(process.cwd(), "package.json"),
		path.resolve(process.cwd(), "..", "package.json"),
		path.resolve(process.cwd(), "..", "..", "package.json"),
	];
	for (const candidate of candidates) {
		if (!fs.existsSync(candidate)) continue;
		const parsed = JSON.parse(fs.readFileSync(candidate, "utf8")) as RootPackageJson;
		if (parsed.name === "toolsusy" && parsed.version) {
			return parsed.version.replace(/^v/, "");
		}
	}
	return "0.12.0";
}

export const RELEASE_VERSION = readRootVersion();
export const RELEASE_TAG = `v${RELEASE_VERSION}`;
export const RELEASE_DOWNLOAD_BASE = `${REPO_URL}/releases/download/${RELEASE_TAG}`;

export type InstallerUrls = {
	windows: string;
	macos: string;
	linux: string;
};

/**
 * Direct GitHub Release asset download URLs for the desktop installers.
 * Must match scripts/build-windows.sh, desktop/packaging/macos/build-dmg.sh,
 * and desktop/packaging/linux/build-appimage.sh.
 * Never point landing-page OS download buttons to /releases/latest.
 */
export function installerDownloadUrls(version = RELEASE_VERSION): InstallerUrls {
	const clean = version.replace(/^v/, "");
	const slug = clean.replaceAll(".", "-");
	const base = `${REPO_URL}/releases/download/v${clean}`;
	return {
		windows: `${base}/toolsusy-${slug}-windows-amd64-setup.exe`,
		macos: `${base}/toolsusy-${slug}-darwin-arm64.dmg`,
		linux: `${base}/toolsusy-${slug}-linux-amd64.AppImage`,
	};
}

/**
 * The command that starts the stack from this repository: Postgres, ClamAV and the app on port 3000.
 * Set APP_KEY in the environment first. The image tag latest moves only on a stable release.
 */
export function dockerRunCommand(): string {
	return ['export APP_KEY="base64:$(openssl rand -base64 32)"', "docker compose up -d --build --wait"].join("\n");
}
